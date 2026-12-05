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
	set := func(writer string) {
		t.Helper()
		if err := st.SetDeployCloneLines(ctx, app.FirstDeployID, writer); err != nil {
			t.Fatal(err)
		}
	}
	before := read()
	if before.CloneLines != "" {
		t.Fatalf("a row with no record reads %q", before.CloneLines)
	}

	set(appv1alpha1.CloneLinesNarration)
	if got := read().CloneLines; got != appv1alpha1.CloneLinesNarration {
		t.Fatalf("clone lines = %q, want the first record %q", got, appv1alpha1.CloneLinesNarration)
	}
	// w6/m786: a direct publish that handed its release to the native build
	// gives way to the build's record, which then stands.
	set(appv1alpha1.CloneLinesBuild)
	set(appv1alpha1.CloneLinesNarration)
	d := read()
	if d.CloneLines != appv1alpha1.CloneLinesBuild {
		t.Fatalf("clone lines = %q, want the build's %q over the narration", d.CloneLines, appv1alpha1.CloneLinesBuild)
	}
	if !d.UpdatedAt.Equal(before.UpdatedAt) {
		t.Errorf("the record moved updated_at from %v to %v", before.UpdatedAt, d.UpdatedAt)
	}

	if _, err := pool.Exec(ctx, `UPDATE deploys SET clone_lines = NULL, status = 'live', finished_at = now() WHERE id = $1`, app.FirstDeployID); err != nil {
		t.Fatal(err)
	}
	set(appv1alpha1.CloneLinesBuild)
	if got := read().CloneLines; got != "" {
		t.Fatalf("a terminal row took a record: %q", got)
	}
}
