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

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"

	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// w22/073: a created or queued row keeps each dependency wait once, in the
// order added, the deploy read carries them back, a row with none reads nil, a
// row that left the queue takes no more, and none of it touches updated_at.
func TestPGDeployQueuedWaitsKeepEachWaitOnceWhileQueued(t *testing.T) {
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
	ten, err := st.CreateWorkspace(ctx, fmt.Sprintf("queued-waits-%d", time.Now().UnixNano()), PlanHobby, "test-queued-waits")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.DeleteTenant(ctx, ten.ID) }()
	app, err := st.CreateApp(ctx, App{
		TenantID: ten.ID, Name: "web", Image: "docker.io/mzdotai/otari:0.2.0", Type: "web_service",
		Port: 8000, Replicas: 1, Tier: "starter",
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
	add := func(w DeployQueuedWait) {
		t.Helper()
		if err := st.AddDeployQueuedWait(ctx, app.FirstDeployID, w); err != nil {
			t.Fatal(err)
		}
	}
	before := read()
	if before.QueuedWaits != nil {
		t.Fatalf("a row with no wait reads %+v, want nil", before.QueuedWaits)
	}
	db := DeployQueuedWait{Reason: appv1alpha1.ReasonDatastorePending, Message: "Waiting for linked database dpg-otari to become available"}
	kv := DeployQueuedWait{Reason: appv1alpha1.ReasonDatastorePending, Message: "Waiting for linked Key Value red-otari to become available"}
	add(db)
	add(db)
	if _, err := pool.Exec(ctx, `UPDATE deploys SET status = $2 WHERE id = $1`, app.FirstDeployID, DeployQueued); err != nil {
		t.Fatal(err)
	}
	add(kv)
	add(db)
	// A wait message quoting a condition message with NUL or invalid UTF-8
	// must still store: queued_waits is jsonb, which refuses both.
	bad := DeployQueuedWait{Reason: appv1alpha1.ReasonServicePending, Message: "badwait"}
	add(DeployQueuedWait{Reason: appv1alpha1.ReasonServicePending, Message: "bad\x00wait\xff"})
	got := read()
	if !slices.Equal(got.QueuedWaits, []DeployQueuedWait{db, kv, bad}) {
		t.Fatalf("queued waits = %+v, want [%+v %+v %+v]", got.QueuedWaits, db, kv, bad)
	}
	if !got.UpdatedAt.Equal(before.UpdatedAt) {
		t.Errorf("a wait moved updated_at from %v to %v", before.UpdatedAt, got.UpdatedAt)
	}

	if _, err := st.TransitionDeploy(ctx, app.FirstDeployID, DeployUpdateInProgress, RanImage{}, "", "", "", nil); err != nil {
		t.Fatal(err)
	}
	add(DeployQueuedWait{Reason: appv1alpha1.ReasonServicePending, Message: "Waiting for linked service srv-x to go live"})
	if got := read(); got.Status != DeployUpdateInProgress || !slices.Equal(got.QueuedWaits, []DeployQueuedWait{db, kv, bad}) {
		t.Fatalf("after the start: status %q waits %+v, want update_in_progress keeping [%+v %+v %+v]", got.Status, got.QueuedWaits, db, kv, bad)
	}
}
