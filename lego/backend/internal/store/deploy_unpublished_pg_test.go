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
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bex-co/bex/lego/backend/internal/testenv"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w8-routine/m988: an open static deploy row takes what its publish left out
// once, reads it back as written, and keeps updated_at; a terminal row takes
// nothing, and a row with no record reads none.
func TestPGDeployUnpublishedStampsAnOpenRowOnce(t *testing.T) {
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
	ten, err := st.CreateWorkspace(ctx, fmt.Sprintf("unpublished-%d", time.Now().UnixNano()), PlanHobby, "test-unpublished")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.DeleteTenant(ctx, ten.ID) }()
	app, err := st.CreateApp(ctx, App{
		TenantID: ten.ID, Name: "site", Repo: "https://github.com/bex-co/hello-static", Type: "static_site",
		Branch: "main", Port: 80, Replicas: 1, Tier: "free",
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
	if before.Unpublished != nil {
		t.Fatalf("new row had Unpublished = %+v", before.Unpublished)
	}
	if err := st.SetDeployUnpublished(ctx, app.FirstDeployID, DeployUnpublished{}); err != nil || read().Unpublished != nil {
		t.Fatalf("an empty record stamped the row: %+v, %v", read().Unpublished, err)
	}
	rec := DeployUnpublished{More: 2, Files: []DeployUnpublishedFile{
		{Path: `caf\xe9-l1.txt`, Reason: appv1alpha1.UnpublishedNotUTF8},
		{Path: `a\x0ab.txt`, Reason: appv1alpha1.UnpublishedLineFeed},
		{Path: "dddd…dddd/f.txt", Reason: appv1alpha1.UnpublishedTooLong},
	}}
	if err := st.SetDeployUnpublished(ctx, app.FirstDeployID, rec); err != nil {
		t.Fatal(err)
	}
	if err := st.SetDeployUnpublished(ctx, app.FirstDeployID, DeployUnpublished{More: 9}); err != nil {
		t.Fatal(err)
	}
	after := read()
	if after.Unpublished == nil || !reflect.DeepEqual(*after.Unpublished, rec) {
		t.Fatalf("Unpublished = %+v, want %+v", after.Unpublished, rec)
	}
	if !after.UpdatedAt.Equal(before.UpdatedAt) {
		t.Errorf("SetDeployUnpublished moved updated_at from %v to %v", before.UpdatedAt, after.UpdatedAt)
	}

	if _, err := pool.Exec(ctx, `UPDATE deploys SET unpublished_files = NULL, status = 'live', finished_at = now() WHERE id = $1`, app.FirstDeployID); err != nil {
		t.Fatal(err)
	}
	if err := st.SetDeployUnpublished(ctx, app.FirstDeployID, rec); err != nil {
		t.Fatal(err)
	}
	if got := read().Unpublished; got != nil {
		t.Fatalf("terminal row took Unpublished = %+v", got)
	}
}
