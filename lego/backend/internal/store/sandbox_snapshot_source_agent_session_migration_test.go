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

// Migration 0418 backfills sandbox_snapshots.source_agent_session_id from
// every durable sandbox -> session/build source: ended sandbox_records, live
// agent_session_sandboxes (whose pod has no sandbox_records row yet), reaped
// dispatches, and repo environment builds, scoped to the workspace.
func TestSnapshotSourceAgentSessionMigrationBackfills(t *testing.T) {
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
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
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
	exec(`CREATE SCHEMA migration_0418_snapshot_source_agent_session;
 SET LOCAL search_path TO migration_0418_snapshot_source_agent_session;
 CREATE TABLE sandbox_snapshots (id text PRIMARY KEY, workspace_id text, source_sandbox_id text);
 CREATE TABLE sandbox_records (workspace_id text, sandbox_id text, agent_session_id text NOT NULL DEFAULT '', PRIMARY KEY (workspace_id, sandbox_id));
 CREATE TABLE agent_session_sandboxes (workspace_id text, sandbox_id text, session_id text, PRIMARY KEY (workspace_id, sandbox_id));
 CREATE TABLE agent_session_dispatches (session_id text, turn int, workspace_id text, previous_sandbox_id text NOT NULL DEFAULT '', PRIMARY KEY (session_id, turn));
 CREATE TABLE agent_repo_environment_builds (id text PRIMARY KEY, workspace_id text, sandbox_id text);`)
	for _, s := range [][3]string{
		{"snp-ended", "tea-a", "os-ended"},
		{"snp-live", "tea-a", "os-live"},
		{"snp-reaped", "tea-a", "os-reaped"},
		{"snp-build", "tea-a", "os-build"},
		{"snp-render", "tea-a", "sbx-render"},
		{"snp-foreign", "tea-b", "os-live"},
	} {
		exec(`INSERT INTO sandbox_snapshots VALUES ($1, $2, $3)`, s[0], s[1], s[2])
	}
	exec(`INSERT INTO sandbox_records VALUES ('tea-a', 'os-ended', 'ags-ended'), ('tea-a', 'sbx-render', '')`)
	exec(`INSERT INTO agent_session_sandboxes VALUES ('tea-a', 'os-live', 'ags-live')`)
	exec(`INSERT INTO agent_session_dispatches VALUES ('ags-reaped', 2, 'tea-a', 'os-reaped'), ('ags-fresh', 1, 'tea-a', '')`)
	exec(`INSERT INTO agent_repo_environment_builds VALUES ('aeb-build', 'tea-a', 'os-build'), ('aeb-queued', 'tea-a', NULL)`)
	migration("0418_sandbox_snapshot_source_agent_session.up.sql")

	for id, want := range map[string]string{
		"snp-ended":   "ags-ended",
		"snp-live":    "ags-live",
		"snp-reaped":  "ags-reaped",
		"snp-build":   "aeb-build",
		"snp-render":  "",
		"snp-foreign": "",
	} {
		var got string
		if err := tx.QueryRow(ctx, `SELECT source_agent_session_id FROM sandbox_snapshots WHERE id = $1`, id).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%s source_agent_session_id = %q, want %q", id, got, want)
		}
	}
	// Idempotent, and its rollback removes the column.
	migration("0418_sandbox_snapshot_source_agent_session.up.sql")
	migration("0418_sandbox_snapshot_source_agent_session.down.sql")
	var columns int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns
		WHERE table_schema = 'migration_0418_snapshot_source_agent_session' AND table_name = 'sandbox_snapshots' AND column_name = 'source_agent_session_id'`).Scan(&columns); err != nil {
		t.Fatal(err)
	}
	if columns != 0 {
		t.Error("the down migration left source_agent_session_id")
	}
}
