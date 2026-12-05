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

// w22/025: migration 0365 gives the snapshots captured before it the image
// they descend from, read from their source sandbox's record and followed back
// through the snapshots a source was restored from, within the workspace.
func TestSnapshotSourceBuildMigrationFollowsTheLineage(t *testing.T) {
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
	exec(`CREATE SCHEMA migration_0365_snapshot_source_build;
 SET LOCAL search_path TO migration_0365_snapshot_source_build;
 CREATE TABLE sandbox_records (workspace_id text, sandbox_id text, view jsonb, PRIMARY KEY (workspace_id, sandbox_id));
 CREATE TABLE sandbox_snapshots (id text PRIMARY KEY, workspace_id text, source_sandbox_id text);`)
	for _, r := range [][3]string{
		{"tea-a", "sbx-built", "sbb-one"},
		{"tea-a", "sbx-restored", "snp-first"},
		{"tea-a", "sbx-restored-again", "snp-second"},
		{"tea-a", "sbx-template", "node:20"},
		{"tea-b", "sbx-built", "sbb-two"},
		{"tea-b", "sbx-foreign", "snp-first"},
	} {
		exec(`INSERT INTO sandbox_records VALUES ($1, $2, jsonb_build_object('id', $2::text, 'image', $3::text))`, r[0], r[1], r[2])
	}
	for _, s := range [][3]string{
		{"snp-first", "tea-a", "sbx-built"},
		{"snp-second", "tea-a", "sbx-restored"},
		{"snp-third", "tea-a", "sbx-restored-again"},
		{"snp-template", "tea-a", "sbx-template"},
		{"snp-unrecorded", "tea-a", "sbx-gone"},
		{"snp-other", "tea-b", "sbx-built"},
		{"snp-foreign", "tea-b", "sbx-foreign"},
	} {
		exec(`INSERT INTO sandbox_snapshots VALUES ($1, $2, $3)`, s[0], s[1], s[2])
	}
	sql, err := migrationsFS.ReadFile("migrations/0365_sandbox_snapshot_source_build.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	exec(string(sql))

	for id, want := range map[string]string{
		"snp-first":      "sbb-one",
		"snp-second":     "sbb-one",
		"snp-third":      "sbb-one",
		"snp-template":   "",
		"snp-unrecorded": "",
		"snp-other":      "sbb-two",
		// Its source names another workspace's snapshot, which it cannot
		// descend from.
		"snp-foreign": "",
	} {
		var got *string
		if err := tx.QueryRow(ctx, `SELECT source_build_id FROM sandbox_snapshots WHERE id = $1`, id).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if (got == nil) != (want == "") || got != nil && *got != want {
			t.Errorf("%s descends from %v, want %q", id, got, want)
		}
	}
}
