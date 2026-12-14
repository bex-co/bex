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

	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

func TestPGDeployRollbackRuntimeStampsAnOpenRowOnce(t *testing.T) {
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
	ten, err := st.CreateWorkspace(ctx, fmt.Sprintf("rollback-rt-%d", time.Now().UnixNano()), PlanHobby, "test-rollback-rt")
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

	before := read()
	if before.RollbackRuntimeNote != "" {
		t.Fatalf("new row had RollbackRuntimeNote = %q", before.RollbackRuntimeNote)
	}

	note := "Using current Node 24.22.3 runtime base for rollback"
	if err := st.SetDeployRollbackRuntime(ctx, app.FirstDeployID, note); err != nil {
		t.Fatal(err)
	}
	if err := st.SetDeployRollbackRuntime(ctx, app.FirstDeployID, "second note must be ignored"); err != nil {
		t.Fatal(err)
	}
	after := read()
	if after.RollbackRuntimeNote != note {
		t.Fatalf("RollbackRuntimeNote = %q, want %q", after.RollbackRuntimeNote, note)
	}
	if !after.UpdatedAt.Equal(before.UpdatedAt) {
		t.Errorf("SetDeployRollbackRuntime moved updated_at from %v to %v", before.UpdatedAt, after.UpdatedAt)
	}

	if _, err := pool.Exec(ctx, `UPDATE deploys SET rollback_runtime_note = '', status = 'live', finished_at = now() WHERE id = $1`, app.FirstDeployID); err != nil {
		t.Fatal(err)
	}
	if err := st.SetDeployRollbackRuntime(ctx, app.FirstDeployID, "terminal row must ignore"); err != nil {
		t.Fatal(err)
	}
	if got := read().RollbackRuntimeNote; got != "" {
		t.Fatalf("terminal row took RollbackRuntimeNote = %q", got)
	}
}
