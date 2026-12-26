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

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"

	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// w6/m771: an open row takes how its release was cloned once (a build's
// record over a narration aside, w6/m786), the deploy read
// carries it back, a row with no record reads "", a terminal row keeps what
// it had, and none of it touches updated_at.
func TestPGDeployCloneLinesStampsAnOpenRowOnce(t *testing.T) {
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
	ten, err := st.CreateWorkspace(ctx, fmt.Sprintf("clone-lines-%d", time.Now().UnixNano()), PlanHobby, "test-clone-lines")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.DeleteTenant(ctx, ten.ID) }()
	app, err := st.CreateApp(ctx, App{
		TenantID: ten.ID, Name: "web", Repo: "https://github.com/bex-co/hello-go", Type: "web_service",
		Branch: "main", Port: 10000, Replicas: 1, Tier: "starter",
	})
	if err != nil {
		t.Fatal(err)
	}
	read := func() Deploy {
		t.Helper()
		d, err := st.GetDeploy(ctx, app.ID, app.FirstDeployID)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	set := func(rec DeployCloneLines) {
		t.Helper()
		if err := st.SetDeployCloneLines(ctx, app.FirstDeployID, rec); err != nil {
			t.Fatal(err)
		}
	}
	before := read()
	if before.CloneLines != "" || before.CloneAccessLost || before.CloneStartedAt != nil || before.CloneCheckedOutAt != nil {
		t.Fatalf("a row with no record reads (%q, accessLost=%v, started=%v, checkedOut=%v)", before.CloneLines, before.CloneAccessLost, before.CloneStartedAt, before.CloneCheckedOutAt)
	}

	set(DeployCloneLines{Writer: appv1alpha1.CloneLinesNarration, AccessLost: true})
	if got := read(); got.CloneLines != appv1alpha1.CloneLinesNarration || !got.CloneAccessLost || got.CloneStartedAt != nil || got.CloneCheckedOutAt != nil {
		t.Fatalf("clone lines = (%q, accessLost=%v, started=%v, checkedOut=%v), want (%q, true, nil, nil)", got.CloneLines, got.CloneAccessLost, got.CloneStartedAt, got.CloneCheckedOutAt, appv1alpha1.CloneLinesNarration)
	}
	// A second narration stamp without new moments does not overwrite AccessLost.
	set(DeployCloneLines{Writer: appv1alpha1.CloneLinesNarration, AccessLost: false})
	if got := read(); got.CloneLines != appv1alpha1.CloneLinesNarration || !got.CloneAccessLost {
		t.Fatalf("a later narration stamp rewrote (%q, accessLost=%v)", got.CloneLines, got.CloneAccessLost)
	}
	// w6/225: clone start and checkout moments fill in once each without moving
	// AccessLost or rewriting an already-recorded moment.
	cloneStart := time.Date(2026, 12, 5, 10, 0, 4, 0, time.UTC)
	cloneLater := time.Date(2026, 12, 5, 10, 0, 6, 0, time.UTC)
	cloneCheckout := time.Date(2026, 12, 5, 10, 0, 9, 0, time.UTC)
	set(DeployCloneLines{Writer: appv1alpha1.CloneLinesNarration, AccessLost: false, StartedAt: &cloneStart})
	if got := read(); !got.CloneAccessLost || got.CloneStartedAt == nil || !got.CloneStartedAt.Equal(cloneStart) || got.CloneCheckedOutAt != nil {
		t.Fatalf("after start = (accessLost=%v, started=%v, checkedOut=%v), want (true, %v, nil)", got.CloneAccessLost, got.CloneStartedAt, got.CloneCheckedOutAt, cloneStart)
	}
	// w41/034: git's meters from the checkout are written with its moment,
	// storable (no NUL), and stand with it.
	const meter = "Filtering content:  50% (1/2)\rFiltering content: 100% (2/2), done."
	set(DeployCloneLines{Writer: appv1alpha1.CloneLinesNarration, AccessLost: false, StartedAt: &cloneLater, CheckedOutAt: &cloneCheckout, CheckoutOutput: meter + "\x00"})
	if got := read(); !got.CloneAccessLost || got.CloneStartedAt == nil || !got.CloneStartedAt.Equal(cloneStart) || got.CloneCheckedOutAt == nil || !got.CloneCheckedOutAt.Equal(cloneCheckout) {
		t.Fatalf("after checkout = (accessLost=%v, started=%v, checkedOut=%v), want (true, %v, %v)", got.CloneAccessLost, got.CloneStartedAt, got.CloneCheckedOutAt, cloneStart, cloneCheckout)
	} else if got.CloneCheckoutOutput != meter {
		t.Fatalf("after checkout the checkout output = %q, want %q", got.CloneCheckoutOutput, meter)
	}
	set(DeployCloneLines{Writer: appv1alpha1.CloneLinesNarration, StartedAt: &cloneLater, CheckedOutAt: &cloneLater, CheckoutOutput: "Updating files: 100% (1/1), done."})
	if got := read(); !got.CloneStartedAt.Equal(cloneStart) || !got.CloneCheckedOutAt.Equal(cloneCheckout) || got.CloneCheckoutOutput != meter {
		t.Fatalf("a later stamp moved recorded clone moments: started=%v checkedOut=%v output=%q", got.CloneStartedAt, got.CloneCheckedOutAt, got.CloneCheckoutOutput)
	}
	// w6/m786: a direct publish that handed its release to the native build
	// gives way to the build's record, clearing AccessLost and clone moments,
	// and the build's record then stands.
	set(DeployCloneLines{Writer: appv1alpha1.CloneLinesBuild})
	set(DeployCloneLines{Writer: appv1alpha1.CloneLinesNarration, AccessLost: true, StartedAt: &cloneStart, CheckedOutAt: &cloneCheckout})
	d := read()
	if d.CloneLines != appv1alpha1.CloneLinesBuild || d.CloneAccessLost || d.CloneStartedAt != nil || d.CloneCheckedOutAt != nil || d.CloneCheckoutOutput != "" {
		t.Fatalf("clone lines = (%q, accessLost=%v, started=%v, checkedOut=%v), want (%q, false, nil, nil)", d.CloneLines, d.CloneAccessLost, d.CloneStartedAt, d.CloneCheckedOutAt, appv1alpha1.CloneLinesBuild)
	}
	// w3-routine/259: a build that leaves `==> Cloning from` to the deploy log
	// keeps the clone's start and the lost-access verdict.
	if _, err := pool.Exec(ctx, `UPDATE deploys SET clone_lines = $2, clone_access_lost = true, clone_started_at = $3 WHERE id = $1`, app.FirstDeployID, appv1alpha1.CloneLinesNarration, cloneStart); err != nil {
		t.Fatal(err)
	}
	set(DeployCloneLines{Writer: appv1alpha1.CloneLinesBuild, AccessLost: true, StartedAt: &cloneStart})
	if got := read(); got.CloneLines != appv1alpha1.CloneLinesBuild || !got.CloneAccessLost || got.CloneStartedAt == nil || !got.CloneStartedAt.Equal(cloneStart) || got.CloneCheckedOutAt != nil {
		t.Fatalf("handed over = (%q, accessLost=%v, started=%v, checkedOut=%v), want (%q, true, %v, nil)", got.CloneLines, got.CloneAccessLost, got.CloneStartedAt, got.CloneCheckedOutAt, appv1alpha1.CloneLinesBuild, cloneStart)
	}
	if !d.UpdatedAt.Equal(before.UpdatedAt) {
		t.Errorf("the record moved updated_at from %v to %v", before.UpdatedAt, d.UpdatedAt)
	}

	if _, err := pool.Exec(ctx, `UPDATE deploys SET clone_lines = NULL, clone_access_lost = false, clone_started_at = NULL, clone_checked_out_at = NULL, status = 'live', finished_at = now() WHERE id = $1`, app.FirstDeployID); err != nil {
		t.Fatal(err)
	}
	set(DeployCloneLines{Writer: appv1alpha1.CloneLinesNarration, AccessLost: true, StartedAt: &cloneStart, CheckedOutAt: &cloneCheckout})
	if got := read(); got.CloneLines != "" || got.CloneAccessLost || got.CloneStartedAt != nil || got.CloneCheckedOutAt != nil {
		t.Fatalf("a terminal row took a record: (%q, accessLost=%v, started=%v, checkedOut=%v)", got.CloneLines, got.CloneAccessLost, got.CloneStartedAt, got.CloneCheckedOutAt)
	}
}
