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
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// w10/m778 t002: every path that deletes an apps or tenants row leaves its
// tombstone, and a delete the database never committed (a restore point
// before it) leaves none. Real Postgres, because the triggers and the FK
// cascade are the contract.
func TestProjectionTombstonesPG(t *testing.T) {
	st, pool, tenant := openDatastoreTestStore(t)
	ctx := context.Background()
	newApp := func(t *testing.T, tenantID, name string) App {
		t.Helper()
		a, err := st.CreateApp(ctx, App{TenantID: tenantID, Name: name, Type: "web_service", Image: "nginx:1", Replicas: 1})
		if err != nil {
			t.Fatalf("CreateApp %s: %v", name, err)
		}
		return a
	}
	appRecorded := func(t *testing.T, id string) bool {
		t.Helper()
		ok, err := st.AppDeletionRecorded(ctx, id)
		if err != nil {
			t.Fatalf("AppDeletionRecorded: %v", err)
		}
		return ok
	}
	tenantRecorded := func(t *testing.T, id string) bool {
		t.Helper()
		ok, err := st.TenantDeletionRecorded(ctx, id)
		if err != nil {
			t.Fatalf("TenantDeletionRecorded: %v", err)
		}
		return ok
	}

	t.Run("a live row has none", func(t *testing.T) {
		live := newApp(t, tenant.ID, "still-here")
		if appRecorded(t, live.ID) || tenantRecorded(t, tenant.ID) {
			t.Fatal("a live service or workspace reads as deleted")
		}
	})

	t.Run("service delete", func(t *testing.T) {
		gone := newApp(t, tenant.ID, "deleted-service")
		if err := st.DeleteApp(ctx, gone.ID); err != nil {
			t.Fatal(err)
		}
		if !appRecorded(t, gone.ID) {
			t.Fatal("DeleteApp left no tombstone")
		}
		// An app tombstone is not a workspace tombstone for the same id.
		if tenantRecorded(t, gone.ID) {
			t.Fatal("an app tombstone reads as a workspace's")
		}
	})

	t.Run("a create rolled back", func(t *testing.T) {
		rolled := newApp(t, tenant.ID, "never-ran")
		if err := st.RollbackAppCreation(ctx, rolled.ID); err != nil {
			t.Fatal(err)
		}
		if !appRecorded(t, rolled.ID) {
			t.Fatal("RollbackAppCreation left no tombstone, so a CR projected for it could never be pruned")
		}
	})

	t.Run("project delete leaves services to their own deletes", func(t *testing.T) {
		p, err := st.CreateProject(ctx, tenant.ID, "doomed-project")
		if err != nil {
			t.Fatal(err)
		}
		svc := newApp(t, tenant.ID, "in-project")
		if _, err := pool.Exec(ctx, `UPDATE apps SET project_id = $2 WHERE id = $1`, svc.ID, p.ID); err != nil {
			t.Fatal(err)
		}
		// projects.Service.Delete deletes each service through DeleteApp
		// first; the project row itself only detaches what is left.
		if err := st.DeleteApp(ctx, svc.ID); err != nil {
			t.Fatal(err)
		}
		if err := st.DeleteProject(ctx, p.ID); err != nil {
			t.Fatal(err)
		}
		if !appRecorded(t, svc.ID) {
			t.Fatal("a project's service delete left no tombstone")
		}
	})

	t.Run("workspace delete and its cascade", func(t *testing.T) {
		stamp := fmt.Sprintf("%d", time.Now().UnixNano())
		ws, err := st.CreateWorkspace(ctx, "tombstoned-"+stamp, PlanHobby, "bob-"+stamp)
		if err != nil {
			t.Fatal(err)
		}
		a, b := newApp(t, ws.ID, "first"), newApp(t, ws.ID, "second")
		if err := st.DeleteTenant(ctx, ws.ID); err != nil {
			t.Fatal(err)
		}
		if !tenantRecorded(t, ws.ID) {
			t.Fatal("DeleteTenant left no workspace tombstone")
		}
		for _, row := range []App{a, b} {
			if !appRecorded(t, row.ID) {
				t.Errorf("the cascade from DeleteTenant left no tombstone for %s", row.Name)
			}
		}
	})

	t.Run("a delete never committed leaves none", func(t *testing.T) {
		// A restore to a point before the delete sees exactly this: the row
		// and no tombstone.
		kept := newApp(t, tenant.ID, "restored")
		errRollback := errors.New("roll back")
		err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `DELETE FROM apps WHERE id = $1`, kept.ID); err != nil {
				return err
			}
			var inTx bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM projection_tombstones WHERE kind = 'app' AND id = $1)`, kept.ID).Scan(&inTx); err != nil {
				return err
			}
			if !inTx {
				t.Error("the trigger wrote nothing inside the deleting transaction")
			}
			return errRollback
		})
		if !errors.Is(err, errRollback) {
			t.Fatal(err)
		}
		if appRecorded(t, kept.ID) {
			t.Fatal("a rolled-back delete left a tombstone")
		}
		if _, err := st.GetApp(ctx, kept.ID); err != nil {
			t.Fatalf("the row did not come back: %v", err)
		}
	})

	t.Run("retention drops only aged tombstones", func(t *testing.T) {
		old, recent := newApp(t, tenant.ID, "long-gone"), newApp(t, tenant.ID, "just-gone")
		for _, a := range []App{old, recent} {
			if err := st.DeleteApp(ctx, a.ID); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := pool.Exec(ctx, `UPDATE projection_tombstones SET deleted_at = now() - interval '31 days' WHERE kind = 'app' AND id = $1`, old.ID); err != nil {
			t.Fatal(err)
		}
		n, err := st.PruneProjectionTombstones(ctx, time.Now().Add(-ProjectionTombstoneRetention))
		if err != nil {
			t.Fatal(err)
		}
		if n < 1 {
			t.Errorf("pruned %d tombstones, want at least the aged one", n)
		}
		if appRecorded(t, old.ID) {
			t.Error("an aged tombstone survived retention")
		}
		if !appRecorded(t, recent.ID) {
			t.Error("retention dropped a recent tombstone")
		}
	})
}

// The migration's down half removes everything its up half adds, and the up
// half applies again after it: run in a throwaway schema with just the two
// tables the triggers hang on.
func TestProjectionTombstonesMigrationRoundTrip(t *testing.T) {
	_, pool, _ := openDatastoreTestStore(t)
	ctx := context.Background()
	up, err := migrationsFS.ReadFile("migrations/0364_projection_tombstones.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	down, err := migrationsFS.ReadFile("migrations/0364_projection_tombstones.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `
		CREATE SCHEMA migration_0364_tombstones;
		SET LOCAL search_path TO migration_0364_tombstones;
		CREATE TABLE tenants (id text PRIMARY KEY);
		CREATE TABLE apps (id text PRIMARY KEY, tenant_id text NOT NULL REFERENCES tenants (id) ON DELETE CASCADE);
		INSERT INTO tenants VALUES ('tea-a'), ('tea-b');
		INSERT INTO apps VALUES ('srv-1', 'tea-a'), ('srv-2', 'tea-b');
	`); err != nil {
		t.Fatal(err)
	}
	tombstones := func(t *testing.T) []string {
		t.Helper()
		rows, err := tx.Query(ctx, `SELECT kind || '/' || id FROM projection_tombstones ORDER BY 1`)
		if err != nil {
			t.Fatal(err)
		}
		got, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply up: %v", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM apps WHERE id = 'srv-1'; DELETE FROM tenants WHERE id = 'tea-b'`); err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(tombstones(t)); got != "[app/srv-1 app/srv-2 workspace/tea-b]" {
		t.Fatalf("tombstones after a delete and a cascade = %s", got)
	}
	if _, err := tx.Exec(ctx, string(down)); err != nil {
		t.Fatalf("apply down: %v", err)
	}
	var leftovers int
	if err := tx.QueryRow(ctx, `
		SELECT (SELECT count(*) FROM pg_tables WHERE schemaname = 'migration_0364_tombstones' AND tablename = 'projection_tombstones')
		     + (SELECT count(*) FROM pg_trigger WHERE tgname LIKE '%record_projection_tombstone')
		     + (SELECT count(*) FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
		        WHERE n.nspname = 'migration_0364_tombstones' AND p.proname = 'bex_record_projection_tombstone')`).Scan(&leftovers); err != nil {
		t.Fatal(err)
	}
	// The public schema's own triggers stay: only this schema's must be gone.
	var publicTriggers int
	if err := tx.QueryRow(ctx, `
		SELECT count(*) FROM pg_trigger tg JOIN pg_class c ON c.oid = tg.tgrelid JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE tg.tgname LIKE '%record_projection_tombstone' AND n.nspname <> 'migration_0364_tombstones'`).Scan(&publicTriggers); err != nil {
		t.Fatal(err)
	}
	if leftovers != publicTriggers {
		t.Fatalf("down left %d objects of the migration behind", leftovers-publicTriggers)
	}
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("re-apply up: %v", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM tenants WHERE id = 'tea-a'`); err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(tombstones(t)); got != "[workspace/tea-a]" {
		t.Fatalf("tombstones after re-applying up = %s", got)
	}
}
