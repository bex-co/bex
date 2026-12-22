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
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// w41/002: migration 0434 moves a group at the old 1,000 ceiling to the new
// 10,000 one, so an existing group follows Render's raised per-group number
// (its plan caps it on read), and leaves a lower limit and updated_at alone.
// The down migration puts every row back under 1,000.
func TestSandboxGroupConcurrencyCeilingMigration(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := t.Context()
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	exec := func(sql string) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	migration := func(path string) {
		t.Helper()
		sql, err := migrationsFS.ReadFile("migrations/" + path)
		if err != nil {
			t.Fatal(err)
		}
		exec(string(sql))
	}
	exec(`CREATE SCHEMA migration_0434_group_ceiling;
 SET LOCAL search_path TO migration_0434_group_ceiling;
 CREATE TABLE sandbox_groups (id text PRIMARY KEY, concurrency_limit integer NOT NULL, updated_at timestamptz NOT NULL);
 INSERT INTO sandbox_groups VALUES
   ('default', 1000, '2026-12-01T00:00:00Z'),
   ('lowered', 7, '2026-12-01T00:00:00Z'),
   ('below', 999, '2026-12-01T00:00:00Z');`)
	limits := func() map[string]int {
		t.Helper()
		rows, err := tx.Query(ctx, `SELECT id, concurrency_limit FROM sandbox_groups WHERE updated_at = '2026-12-01T00:00:00Z'`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		got := map[string]int{}
		for rows.Next() {
			var id string
			var n int
			if err := rows.Scan(&id, &n); err != nil {
				t.Fatal(err)
			}
			got[id] = n
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		return got
	}
	migration("0434_sandbox_group_concurrency_ceiling.up.sql")
	if got := limits(); got["default"] != 10000 || got["lowered"] != 7 || got["below"] != 999 || len(got) != 3 {
		t.Fatalf("after 0434 up, limits = %v; want default 10000, lowered 7, below 999 and updated_at kept", got)
	}
	migration("0434_sandbox_group_concurrency_ceiling.down.sql")
	if got := limits(); got["default"] != 1000 || got["lowered"] != 7 || got["below"] != 999 || len(got) != 3 {
		t.Fatalf("after 0434 down, limits = %v; want default 1000, lowered 7, below 999", got)
	}
}
