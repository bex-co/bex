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
	"maps"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func TestDomainClaimMigrationRoundTrip(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	up, err := migrationsFS.ReadFile("migrations/0086_domain_claim_state.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	down, err := migrationsFS.ReadFile("migrations/0086_domain_claim_state.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `
		CREATE SCHEMA migration_0086_domain_claims;
		SET LOCAL search_path TO migration_0086_domain_claims;
		CREATE TABLE domains (
			id text PRIMARY KEY,
			app_id text NOT NULL,
			host text NOT NULL UNIQUE,
			is_primary boolean NOT NULL DEFAULT false,
			created_at timestamptz NOT NULL DEFAULT now()
		);
		INSERT INTO domains (id, app_id, host) VALUES ('old', 'app', 'live.example.com');
	`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply 0086: %v", err)
	}
	var state string
	var challenge *string
	var verifiedAt *time.Time
	if err := tx.QueryRow(ctx, `SELECT claim_state, challenge, verified_at FROM domains WHERE id = 'old'`).Scan(&state, &challenge, &verifiedAt); err != nil {
		t.Fatal(err)
	}
	if state != "verified" || challenge != nil || verifiedAt == nil {
		t.Fatalf("backfill = state %q challenge %v verifiedAt %v", state, challenge, verifiedAt)
	}
	// A pre-m84 replica omits the new columns after the schema lands. Its
	// synchronous DNS proof remains the admission gate, so the rolling-safe
	// default must accept and preserve that row as verified.
	if _, err := tx.Exec(ctx, `INSERT INTO domains (id, app_id, host) VALUES ('rolling-old-writer', 'app', 'rolling.example.com')`); err != nil {
		t.Fatalf("pre-m84 writer after migration: %v", err)
	}
	if err := tx.QueryRow(ctx, `SELECT claim_state FROM domains WHERE id = 'rolling-old-writer'`).Scan(&state); err != nil || state != "verified" {
		t.Fatalf("pre-m84 writer state = %q err=%v, want verified", state, err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO domains (id, app_id, host, claim_state, challenge) VALUES ('new', 'app', 'pending.example.com', 'pending', 'proof')`); err != nil {
		t.Fatalf("insert pending row: %v", err)
	}
	if _, err := tx.Exec(ctx, `SAVEPOINT before_unsafe_down`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, string(down)); err == nil {
		t.Fatal("0086 down migration accepted a pending claim")
	}
	if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT before_unsafe_down`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM domains WHERE claim_state = 'pending'`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, string(down)); err != nil {
		t.Fatalf("safe 0086 rollback: %v", err)
	}
}

// TestCLIRefreshMigrationRoundTrip applies and rolls back 0082 in an isolated
// schema against real Postgres. It also guards the credential boundary: the
// request key is fixed-width bytea and no raw inbound refresh-token column
// exists.
func TestCLIRefreshMigrationRoundTrip(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	up, err := migrationsFS.ReadFile("migrations/0082_cli_refresh_idempotency.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	down, err := migrationsFS.ReadFile("migrations/0082_cli_refresh_idempotency.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `
		CREATE SCHEMA migration_0082_roundtrip;
		SET LOCAL search_path TO migration_0082_roundtrip;
	`); err != nil {
		t.Fatalf("prepare isolated schema: %v", err)
	}
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply 0082: %v", err)
	}

	var hashColumns, rawTokenColumns int
	if err := tx.QueryRow(ctx, `
		SELECT
			count(*) FILTER (WHERE column_name = 'token_hash' AND data_type = 'bytea'),
			count(*) FILTER (WHERE column_name IN ('refresh_token', 'raw_refresh_token'))
		FROM information_schema.columns
		WHERE table_schema = 'migration_0082_roundtrip'
		  AND table_name = 'cli_refresh_idempotency'
	`).Scan(&hashColumns, &rawTokenColumns); err != nil {
		t.Fatal(err)
	}
	if hashColumns != 1 || rawTokenColumns != 0 {
		t.Fatalf("0082 columns: hash(bytea)=%d raw-token=%d, want 1 and 0", hashColumns, rawTokenColumns)
	}

	if _, err := tx.Exec(ctx, string(down)); err != nil {
		t.Fatalf("roll back 0082: %v", err)
	}
	var remains bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM information_schema.tables
			WHERE table_schema = 'migration_0082_roundtrip'
			  AND table_name = 'cli_refresh_idempotency'
		)
	`).Scan(&remains); err != nil {
		t.Fatal(err)
	}
	if remains {
		t.Fatal("0082 down migration left cli_refresh_idempotency behind")
	}
}

// TestOwnershipErrorNoMisowned confirms CheckOwnership returns nil when all
// tables are owned by the application role (the happy path).
func TestOwnershipErrorNoMisowned(t *testing.T) {
	if err := ownershipError(nil); err != nil {
		t.Errorf("ownershipError(nil) = %v, want nil", err)
	}
	if err := ownershipError([]string{}); err != nil {
		t.Errorf("ownershipError([]) = %v, want nil", err)
	}
}

// TestOwnershipErrorDetectsMisowned confirms CheckOwnership returns a
// descriptive error listing mis-owned tables — the failure mode of the
// 2026-07-12 incident where tenant_invites was owned by postgres instead of
// bex, causing "permission denied for table tenant_invites" on every
// invite-redemption call.
func TestOwnershipErrorDetectsMisowned(t *testing.T) {
	err := ownershipError([]string{
		"tenant_invites (owner: postgres)",
		"tenants (owner: postgres)",
	})
	if err == nil {
		t.Fatal("ownershipError with mis-owned tables returned nil, want error")
	}
	msg := err.Error()
	for _, want := range []string{"tenant_invites", "tenants", "0013", "OWNER TO"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error message missing %q: %s", want, msg)
		}
	}
}

// TestCheckOwnershipAfterMigration is an integration test (skipped without
// BEX_TEST_DB_URI) that verifies CheckOwnership returns nil after the
// embedded migrations run — confirming every public table is owned by the
// application role and the SQL query itself is valid.
func TestCheckOwnershipAfterMigration(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	if err := Migrate(uri); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()
	if err := CheckOwnership(ctx, pool); err != nil {
		t.Errorf("CheckOwnership after clean migration: %v", err)
	}
}

// TestNotificationDeployStartedMigrationRepairsSkippedPrerequisite reproduces
// the production 2026-07-15 failure: an older database had advanced past the
// renumbered 0013 migration without ever creating notification_settings, so
// 0028's ALTER TABLE dirtied the migration and blocked bex-api startup. Execute
// 0028 in an isolated schema with only its tenants prerequisite and require it
// to build the complete final table from scratch.
func TestNotificationDeployStartedMigrationRepairsSkippedPrerequisite(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()

	sql, err := migrationsFS.ReadFile("migrations/0028_notification_deploy_started.up.sql")
	if err != nil {
		t.Fatalf("read migration: %v", err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `
		CREATE SCHEMA migration_0028_repair;
		SET LOCAL search_path TO migration_0028_repair;
		CREATE TABLE tenants (id text PRIMARY KEY);
	`); err != nil {
		t.Fatalf("prepare skipped-prerequisite schema: %v", err)
	}
	if _, err := tx.Exec(ctx, string(sql)); err != nil {
		t.Fatalf("migration 0028 against missing notification_settings: %v", err)
	}

	var columns int
	if err := tx.QueryRow(ctx, `
		SELECT count(*)
		FROM information_schema.columns
		WHERE table_schema = 'migration_0028_repair'
		  AND table_name = 'notification_settings'
		  AND column_name IN ('id', 'tenant_id', 'subject', 'deploy_started',
		                      'deploy_succeeded', 'deploy_failed', 'created_at', 'updated_at')
	`).Scan(&columns); err != nil {
		t.Fatalf("inspect repaired columns: %v", err)
	}
	if columns != 8 {
		t.Errorf("repaired notification_settings has %d expected columns, want 8", columns)
	}

	var indexes int
	if err := tx.QueryRow(ctx, `
		SELECT count(*)
		FROM pg_indexes
		WHERE schemaname = 'migration_0028_repair'
		  AND tablename = 'notification_settings'
		  AND indexname = 'notification_settings_member_idx'
	`).Scan(&indexes); err != nil {
		t.Fatalf("inspect repaired index: %v", err)
	}
	if indexes != 1 {
		t.Errorf("repaired notification_settings member indexes = %d, want 1", indexes)
	}
}

func TestDeployLifecycleMigrationBackfillsOldRows(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()

	sql, err := migrationsFS.ReadFile("migrations/0033_deploy_lifecycle.up.sql")
	if err != nil {
		t.Fatalf("read migration: %v", err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `
		CREATE SCHEMA migration_0033_deploy_lifecycle;
		SET LOCAL search_path TO migration_0033_deploy_lifecycle;
		CREATE TABLE deploys (
			id text PRIMARY KEY,
			app_id text NOT NULL,
			status text NOT NULL,
			created_at timestamptz NOT NULL,
			finished_at timestamptz
		);
		INSERT INTO deploys (id, app_id, status, created_at, finished_at) VALUES
			('dep-old-live', 'srv-1', 'live', '2026-07-01T00:00:00Z', '2026-07-01T00:01:00Z'),
			('dep-old-open', 'srv-2', 'update_in_progress', '2026-07-01T00:02:00Z', NULL),
			('dep-new-open', 'srv-2', 'update_in_progress', '2026-07-01T00:03:00Z', NULL);
	`); err != nil {
		t.Fatalf("prepare old deploy schema: %v", err)
	}
	if _, err := tx.Exec(ctx, string(sql)); err != nil {
		t.Fatalf("migration 0031 against old deploy rows: %v", err)
	}

	var liveUpdated, liveFinished, openUpdated, openCreated time.Time
	if err := tx.QueryRow(ctx, `SELECT updated_at, finished_at FROM deploys WHERE id = 'dep-old-live'`).Scan(&liveUpdated, &liveFinished); err != nil {
		t.Fatal(err)
	}
	if !liveUpdated.Equal(liveFinished) {
		t.Errorf("closed old row updated_at=%s, want finished_at=%s", liveUpdated, liveFinished)
	}
	var oldStatus string
	var oldFinished *time.Time
	if err := tx.QueryRow(ctx, `SELECT status, created_at, updated_at, finished_at FROM deploys WHERE id = 'dep-old-open'`).Scan(&oldStatus, &openCreated, &openUpdated, &oldFinished); err != nil {
		t.Fatal(err)
	}
	if oldStatus != DeployCanceled || oldFinished == nil || !openUpdated.Equal(*oldFinished) {
		t.Errorf("superseded old open row = status %q updated %s finished %v, want canceled at one transition timestamp", oldStatus, openUpdated, oldFinished)
	}
	var newestStatus string
	if err := tx.QueryRow(ctx, `SELECT status FROM deploys WHERE id = 'dep-new-open'`).Scan(&newestStatus); err != nil {
		t.Fatal(err)
	}
	if newestStatus != DeployUpdateInProgress {
		t.Errorf("newest old open row status = %q, want update_in_progress", newestStatus)
	}
	if openCreated.IsZero() {
		t.Fatal("old row is no longer readable after migration")
	}
}

func TestDeployOverlapQueueMigrationPreservesActiveOnDown(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()

	up, err := migrationsFS.ReadFile("migrations/0080_deploy_overlap_queue.up.sql")
	if err != nil {
		t.Fatalf("read up migration: %v", err)
	}
	down, err := migrationsFS.ReadFile("migrations/0080_deploy_overlap_queue.down.sql")
	if err != nil {
		t.Fatalf("read down migration: %v", err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `
		CREATE SCHEMA migration_0080_deploy_overlap_queue;
		SET LOCAL search_path TO migration_0080_deploy_overlap_queue;
		CREATE TABLE deploys (
			id text PRIMARY KEY,
			app_id text NOT NULL,
			status text NOT NULL,
			created_at timestamptz NOT NULL,
			updated_at timestamptz NOT NULL,
			finished_at timestamptz
		);
		CREATE UNIQUE INDEX deploys_one_open_per_app_idx ON deploys (app_id)
		WHERE status IN ('created', 'queued', 'build_in_progress', 'pre_deploy_in_progress', 'update_in_progress');
		INSERT INTO deploys (id, app_id, status, created_at, updated_at)
		VALUES ('dep-active', 'srv-1', 'queued', '2026-08-16T00:00:00Z', '2026-08-16T00:00:00Z');
	`); err != nil {
		t.Fatalf("prepare old schema: %v", err)
	}
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply up migration: %v", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO deploys (id, app_id, status, overlap_pending, created_at, updated_at)
		VALUES ('dep-queued', 'srv-1', 'queued', true, '2026-08-16T00:01:00Z', '2026-08-16T00:01:00Z')
	`); err != nil {
		t.Fatalf("active plus queued should satisfy new indexes: %v", err)
	}
	if _, err := tx.Exec(ctx, string(down)); err != nil {
		t.Fatalf("apply down migration: %v", err)
	}

	var activeStatus, queuedStatus string
	var queuedFinished *time.Time
	if err := tx.QueryRow(ctx, `SELECT status FROM deploys WHERE id = 'dep-active'`).Scan(&activeStatus); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `SELECT status, finished_at FROM deploys WHERE id = 'dep-queued'`).Scan(&queuedStatus, &queuedFinished); err != nil {
		t.Fatal(err)
	}
	if activeStatus != DeployQueued || queuedStatus != DeployCanceled || queuedFinished == nil {
		t.Fatalf("down-migrated active/queued = %q / %q finished=%v, want queued-active / canceled+finished", activeStatus, queuedStatus, queuedFinished)
	}
}

func TestAgentSessionTurnPersistenceMigrationBackfillsRecoverableIntent(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()
	up, err := migrationsFS.ReadFile("migrations/0081_agent_session_turn_persistence.up.sql")
	if err != nil {
		t.Fatalf("read up migration: %v", err)
	}
	down, err := migrationsFS.ReadFile("migrations/0081_agent_session_turn_persistence.down.sql")
	if err != nil {
		t.Fatalf("read down migration: %v", err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `
		CREATE SCHEMA migration_0081_agent_session_turns;
		SET LOCAL search_path TO migration_0081_agent_session_turns;
		CREATE TABLE agent_sessions (id text PRIMARY KEY, agent_config jsonb NOT NULL, turns int NOT NULL);
		CREATE TABLE agent_session_transcripts (
			session_id text NOT NULL REFERENCES agent_sessions(id) ON DELETE CASCADE,
			seq bigint NOT NULL,
			turn int NOT NULL,
			part jsonb NOT NULL,
			PRIMARY KEY (session_id, seq)
		);
		INSERT INTO agent_sessions VALUES
			('ags-creating', '{"task":"accepted before dispatch"}', 0),
			('ags-steered', '{"task":"recoverable initial only"}', 2),
			('ags-empty', '{"task":""}', 0);
		INSERT INTO agent_session_transcripts VALUES
			('ags-steered', 5, 1, '{"type":"start"}'),
			('ags-steered', 6, 1, '{"type":"text"}'),
			('ags-steered', 9, 2, '{"type":"text"}');
	`); err != nil {
		t.Fatalf("prepare old schema: %v", err)
	}
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply up migration: %v", err)
	}
	var turnRows int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM agent_session_turns`).Scan(&turnRows); err != nil || turnRows != 2 {
		t.Fatalf("legacy prompt backfill rows=%d err=%v, want creating + dispatched initial prompts", turnRows, err)
	}
	var creatingPrompt string
	if err := tx.QueryRow(ctx, `SELECT prompt FROM agent_session_turns WHERE session_id='ags-creating' AND turn=1`).Scan(&creatingPrompt); err != nil || creatingPrompt != "accepted before dispatch" {
		t.Fatalf("creating-session prompt=%q err=%v", creatingPrompt, err)
	}
	rows, err := tx.Query(ctx, `SELECT part_index FROM agent_session_transcripts ORDER BY seq`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var indexes []int64
	for rows.Next() {
		var index int64
		if err := rows.Scan(&index); err != nil {
			t.Fatal(err)
		}
		indexes = append(indexes, index)
	}
	if len(indexes) != 3 || indexes[0] != 0 || indexes[1] != 1 || indexes[2] != 0 {
		t.Fatalf("turn-local backfill indexes=%v, want [0 1 0]", indexes)
	}
	if _, err := tx.Exec(ctx, `SAVEPOINT duplicate_part_index`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO agent_session_transcripts (session_id, seq, turn, part_index, part) VALUES ('ags-steered', 10, 2, 0, '{}')`); err == nil {
		t.Fatal("turn-local transcript identity accepted a duplicate part index")
	}
	if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT duplicate_part_index`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, string(down)); err != nil {
		t.Fatalf("apply down migration: %v", err)
	}
}

func TestServiceEventIndexMigrationBackfillsAndMaintainsEverySource(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()

	up, err := migrationsFS.ReadFile("migrations/0083_service_event_index.up.sql")
	if err != nil {
		t.Fatalf("read up migration: %v", err)
	}
	down, err := migrationsFS.ReadFile("migrations/0083_service_event_index.down.sql")
	if err != nil {
		t.Fatalf("read down migration: %v", err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `
		CREATE SCHEMA migration_0083_service_events;
		SET LOCAL search_path TO migration_0083_service_events;
		CREATE TABLE tenants (id text PRIMARY KEY, name text NOT NULL);
		CREATE TABLE apps (
			id text PRIMARY KEY,
			tenant_id text NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
			name text NOT NULL
		);
		CREATE TABLE deploys (
			id text PRIMARY KEY,
			app_id text NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
			trigger text NOT NULL DEFAULT '',
			image text NOT NULL DEFAULT '',
			commit text NOT NULL DEFAULT '',
			commit_message text NOT NULL DEFAULT '',
			status text NOT NULL DEFAULT '',
			created_at timestamptz NOT NULL DEFAULT now(),
			started_at timestamptz,
			finished_at timestamptz,
			pre_deploy_status text NOT NULL DEFAULT ''
		);
		CREATE TABLE audit_events (
			id text PRIMARY KEY,
			workspace_id text NOT NULL,
			caller text NOT NULL DEFAULT '',
			verb text NOT NULL,
			target text NOT NULL DEFAULT '',
			target_name text NOT NULL DEFAULT '',
			outcome text NOT NULL,
			at timestamptz NOT NULL,
			plan_from text,
			plan_to text,
			instance_count_from integer,
			instance_count_to integer,
			autoscaling_min_from integer,
			autoscaling_max_from integer,
			autoscaling_min_to integer,
			autoscaling_max_to integer,
			auto_deploy_enabled boolean
		);
		CREATE TABLE service_event_facts (
			source_key text PRIMARY KEY,
			app_id text NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
			fact_type text NOT NULL
		);

		INSERT INTO tenants VALUES ('tea-owner', 'acme');
		INSERT INTO apps VALUES ('srv-app', 'tea-owner', 'api');
		INSERT INTO deploys (id, app_id, status, finished_at)
		VALUES ('dep-old', 'srv-app', 'live', '2026-08-17T12:00:00Z');
		INSERT INTO audit_events (id, workspace_id, verb, target, outcome, at)
		VALUES
			('aud-service', 'tea-owner', 'apps.Restart', 'service:tea-owner-api', 'allowed', '2026-08-17T12:01:00Z'),
			('aud-denied', 'tea-owner', 'apps.Restart', 'service:tea-owner-api', 'denied', '2026-08-17T12:02:00Z');
		INSERT INTO audit_events (id, workspace_id, verb, target, target_name, outcome, at)
		VALUES ('aud-database', 'tea-owner', 'postgres.CreatePostgres', 'database:dpg-orders', 'orders', 'allowed', '2026-08-17T12:03:00Z');
		INSERT INTO service_event_facts VALUES ('observed:srv-app:available:1', 'srv-app', 'server_available');
	`); err != nil {
		t.Fatalf("prepare old schema: %v", err)
	}
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply up migration: %v", err)
	}

	want := map[string]string{
		"dep-old:started":                   ids.Derive(ids.Event, "dep-old:started"),
		"dep-old:ended":                     ids.Derive(ids.Event, "dep-old:ended"),
		"aud-service:":                      ids.Derive(ids.Event, "aud-service:"),
		"aud-database:":                     ids.Derive(ids.Event, "aud-database:"),
		"fact:observed:srv-app:available:1": ids.Derive(ids.Event, "fact:observed:srv-app:available:1"),
	}
	rows, err := tx.Query(ctx, `SELECT event_key, event_id FROM service_event_index ORDER BY event_key`)
	if err != nil {
		t.Fatalf("read backfill: %v", err)
	}
	got := map[string]string{}
	for rows.Next() {
		var key, eventID string
		if err := rows.Scan(&key, &eventID); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		got[key] = eventID
	}
	rows.Close()
	if len(got) != len(want) {
		t.Fatalf("backfilled events = %v, want %v", got, want)
	}
	for key, eventID := range want {
		if got[key] != eventID {
			t.Errorf("SQL id for %q = %q, want Go id %q", key, got[key], eventID)
		}
	}
	var databaseID, databaseName, databaseAppID string
	if err := tx.QueryRow(ctx, `
		SELECT service_id, service_name, COALESCE(app_id, '')
		FROM service_event_index WHERE event_key = 'aud-database:'
	`).Scan(&databaseID, &databaseName, &databaseAppID); err != nil {
		t.Fatal(err)
	}
	if databaseID != "dpg-orders" || databaseName != "orders" || databaseAppID != "" {
		t.Errorf("datastore identity = (%q, %q, %q), want (dpg-orders, orders, empty app)", databaseID, databaseName, databaseAppID)
	}
	var foreign bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM service_event_index WHERE workspace_id = 'tea-foreign' AND event_id = $1)
	`, want["dep-old:started"]).Scan(&foreign); err != nil || foreign {
		t.Fatalf("foreign owner lookup = %v (err %v), want false", foreign, err)
	}

	// Triggers keep new rows and later deploy completion atomic with their source.
	if _, err := tx.Exec(ctx, `
		INSERT INTO deploys (id, app_id, status) VALUES ('dep-new', 'srv-app', 'created');
		UPDATE deploys SET status='live', finished_at='2026-08-17T13:00:00Z' WHERE id='dep-new';
	`); err != nil {
		t.Fatalf("write current deploy: %v", err)
	}
	var deployEntries int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM service_event_index WHERE source='deploy' AND source_row_id='dep-new'`).Scan(&deployEntries); err != nil || deployEntries != 2 {
		t.Fatalf("current deploy index rows = %d (err %v), want started+ended", deployEntries, err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM deploys WHERE id='dep-new'`); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM service_event_index WHERE source='deploy' AND source_row_id='dep-new'`).Scan(&deployEntries); err != nil || deployEntries != 0 {
		t.Fatalf("deleted deploy index rows = %d (err %v), want 0", deployEntries, err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO service_event_facts VALUES ('observed:new', 'srv-app', 'server_failed');
		DELETE FROM service_event_facts WHERE source_key='observed:new';
		INSERT INTO audit_events (id, workspace_id, verb, target, target_name, outcome, at)
		VALUES ('aud-new-kv', 'tea-owner', 'keyvalue.SetPlan', 'keyvalue:red-cache', 'cache', 'allowed', now());
	`); err != nil {
		t.Fatalf("write current fact/audit: %v", err)
	}
	var factEntries int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM service_event_index WHERE source='fact' AND source_row_id='observed:new'`).Scan(&factEntries); err != nil || factEntries != 0 {
		t.Fatalf("deleted fact index rows = %d (err %v), want 0", factEntries, err)
	}
	var kvEntries int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM service_event_index WHERE source='audit' AND source_row_id='aud-new-kv'`).Scan(&kvEntries); err != nil || kvEntries != 1 {
		t.Fatalf("current datastore audit index rows = %d (err %v), want 1", kvEntries, err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM audit_events WHERE id='aud-new-kv'`); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM service_event_index WHERE source='audit' AND source_row_id='aud-new-kv'`).Scan(&kvEntries); err != nil || kvEntries != 0 {
		t.Fatalf("deleted audit index rows = %d (err %v), want 0", kvEntries, err)
	}

	if _, err := tx.Exec(ctx, string(down)); err != nil {
		t.Fatalf("apply down migration: %v", err)
	}
}

func TestEnvironmentAllowListMigrationNormalizesLegacyRows(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()

	sql, err := migrationsFS.ReadFile("migrations/0053_normalize_environment_allowlists.up.sql")
	if err != nil {
		t.Fatalf("read migration: %v", err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `
		CREATE SCHEMA migration_0053_environment_allowlists;
		SET LOCAL search_path TO migration_0053_environment_allowlists;
		CREATE TABLE environments (
			id text PRIMARY KEY,
			ip_allow_list jsonb NOT NULL DEFAULT '[]'::jsonb
		);
		INSERT INTO environments (id, ip_allow_list) VALUES
			('env-legacy', '["203.0.113.0/24", {"cidrBlock":"198.51.100.0/24","description":"office"}]'),
			('env-canonical', '[{"cidrBlock":"192.0.2.0/24","description":"vpn"}]');
	`); err != nil {
		t.Fatalf("prepare legacy environment schema: %v", err)
	}
	if _, err := tx.Exec(ctx, string(sql)); err != nil {
		t.Fatalf("migration 0053 against legacy allowlists: %v", err)
	}

	var normalized, canonical string
	if err := tx.QueryRow(ctx, `SELECT ip_allow_list::text FROM environments WHERE id = 'env-legacy'`).Scan(&normalized); err != nil {
		t.Fatal(err)
	}
	if want := `[{"cidrBlock": "203.0.113.0/24", "description": ""}, {"cidrBlock": "198.51.100.0/24", "description": "office"}]`; normalized != want {
		t.Errorf("normalized legacy allowlist = %s, want %s", normalized, want)
	}
	if err := tx.QueryRow(ctx, `SELECT ip_allow_list::text FROM environments WHERE id = 'env-canonical'`).Scan(&canonical); err != nil {
		t.Fatal(err)
	}
	if want := `[{"cidrBlock": "192.0.2.0/24", "description": "vpn"}]`; canonical != want {
		t.Errorf("canonical allowlist changed = %s, want %s", canonical, want)
	}

	if _, err := tx.Exec(ctx, `SAVEPOINT reject_legacy_write`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE environments SET ip_allow_list = '["10.0.0.0/8"]' WHERE id = 'env-legacy'`); err == nil {
		t.Fatal("migration constraint accepted a legacy bare-CIDR write")
	}
	if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT reject_legacy_write`); err != nil {
		t.Fatal(err)
	}
}

// TestPaymentMethodBoundMigrationAppliesAndRollsBack verifies the isolated
// ADR046 schema change in both directions against real Postgres.
func TestPaymentMethodBoundMigrationAppliesAndRollsBack(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()

	up, err := migrationsFS.ReadFile("migrations/0058_payment_method_bound.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	down, err := migrationsFS.ReadFile("migrations/0058_payment_method_bound.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `
		CREATE SCHEMA migration_0058_payment_marker;
		SET LOCAL search_path TO migration_0058_payment_marker;
		CREATE TABLE billing_provider_mappings (workspace_id text PRIMARY KEY);
	`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply migration 0058: %v", err)
	}
	var exists bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_schema='migration_0058_payment_marker'
			  AND table_name='billing_provider_mappings'
			  AND column_name='payment_method_bound_at'
			  AND data_type='timestamp with time zone'
		)`).Scan(&exists); err != nil || !exists {
		t.Fatalf("column after up exists=%v err=%v", exists, err)
	}
	if _, err := tx.Exec(ctx, string(down)); err != nil {
		t.Fatalf("roll back migration 0058: %v", err)
	}
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_schema='migration_0058_payment_marker'
			  AND table_name='billing_provider_mappings'
			  AND column_name='payment_method_bound_at'
		)`).Scan(&exists); err != nil || exists {
		t.Fatalf("column after down exists=%v err=%v", exists, err)
	}
}

// TestPushDatastoreEventsMigrationRoundTrips applies and rolls back 0109 in an
// isolated schema. m78 shipped its lifecycle events without widening the
// persisted CHECK and the integration test caught it at enqueue time, so the
// probe here is a real INSERT in each direction rather than a catalog lookup:
// after up, a datastore-routed row is accepted; after down, the same row is
// rejected while a service row still lands.
func TestPushDatastoreEventsMigrationRoundTrips(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()

	up, err := migrationsFS.ReadFile("migrations/0109_push_datastore_events.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	down, err := migrationsFS.ReadFile("migrations/0109_push_datastore_events.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// The three constraints 0109 rewrites, in the post-0070 shape it expects,
	// on a stand-in table free of the real one's tenant_members FK.
	if _, err := tx.Exec(ctx, `
		CREATE SCHEMA migration_0109_push_datastore;
		SET LOCAL search_path TO migration_0109_push_datastore;
		CREATE TABLE push_notifications (
		    event_type    text NOT NULL,
		    resource_kind text NOT NULL,
		    resource_id   text NOT NULL,
		    deep_link     text NOT NULL,
		    CONSTRAINT push_notifications_event_type_check
		        CHECK (event_type IN (
		            'deploy_started', 'deploy_succeeded', 'deploy_failed',
		            'server_failed', 'server_available',
		            'service_suspended', 'service_resumed',
		            'cron_failed',
		            'agent_pr_ready', 'agent_failed', 'agent_needs_decision'
		        )),
		    CONSTRAINT push_notifications_resource_check
		        CHECK (
		            (resource_kind = 'service' AND resource_id ~ '^srv-[0-9a-v]{20}$')
		            OR (resource_kind = 'agentSession' AND resource_id ~ '^ags-[0-9a-v]{20}$')
		        ),
		    CONSTRAINT push_notifications_deep_link_check
		        CHECK (
		            (resource_kind = 'service' AND deep_link = '/services/' || resource_id)
		            OR (resource_kind = 'agentSession' AND deep_link = '/sessions/' || resource_id)
		        )
		);
	`); err != nil {
		t.Fatal(err)
	}

	const insertService = `INSERT INTO push_notifications VALUES
		('server_failed', 'service', 'srv-c185th5c2rvvnhbfiltg', '/services/srv-c185th5c2rvvnhbfiltg')`
	datastoreRows := map[string]string{
		"postgres_unavailable": `INSERT INTO push_notifications VALUES
			('postgres_unavailable', 'database', 'dpg-c185th5c2rvvnhbfiltg', '/databases/dpg-c185th5c2rvvnhbfiltg')`,
		"key_value_unhealthy": `INSERT INTO push_notifications VALUES
			('key_value_unhealthy', 'keyValue', 'red-c185th5c2rvvnhbfilth', '/key-values/red-c185th5c2rvvnhbfilth')`,
		"postgres_upgrade_failed": `INSERT INTO push_notifications VALUES
			('postgres_upgrade_failed', 'database', 'dpg-c185th5c2rvvnhbfiltg', '/databases/dpg-c185th5c2rvvnhbfiltg')`,
	}
	// A rejected INSERT aborts the surrounding transaction, so each negative
	// probe runs inside its own savepoint.
	rejects := func(name, statement string) {
		t.Helper()
		if _, err := tx.Exec(ctx, `SAVEPOINT probe`); err != nil {
			t.Fatal(err)
		}
		_, err := tx.Exec(ctx, statement)
		if _, rollbackErr := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT probe`); rollbackErr != nil {
			t.Fatal(rollbackErr)
		}
		if err == nil {
			t.Fatalf("%s was accepted by a CHECK that must reject it", name)
		}
	}
	for name, statement := range datastoreRows {
		rejects(name+" before 0109", statement)
	}

	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply migration 0109: %v", err)
	}
	for name, statement := range datastoreRows {
		if _, err := tx.Exec(ctx, statement); err != nil {
			t.Fatalf("%s rejected after 0109: %v", name, err)
		}
	}
	if _, err := tx.Exec(ctx, insertService); err != nil {
		t.Fatalf("service row rejected after 0109: %v", err)
	}

	if _, err := tx.Exec(ctx, string(down)); err != nil {
		t.Fatalf("roll back migration 0109: %v", err)
	}
	var remaining int
	if err := tx.QueryRow(ctx,
		`SELECT count(*) FROM push_notifications WHERE resource_kind IN ('database', 'keyValue')`).Scan(&remaining); err != nil {
		t.Fatal(err)
	}
	if remaining != 0 {
		t.Fatalf("%d datastore rows survived the down migration — the narrowed CHECK could not have been restored", remaining)
	}
	for name, statement := range datastoreRows {
		rejects(name+" after the down migration", statement)
	}
	if _, err := tx.Exec(ctx, insertService); err != nil {
		t.Fatalf("service row rejected after the down migration: %v", err)
	}
}

// TestMigrationNumbersAreUnique guards against a bug class that has bitten
// this migrations directory repeatedly: golang-migrate keys a migration off
// its leading NNNN_ number, so two files sharing one is at best a refused
// Migrate() (a duplicate-version error) and at worst — after a manual
// renumber — a SILENTLY skipped migration on a database whose
// schema_migrations version is already past it (see 0012_audit_target.up.sql's
// "HAZARD WORTH KNOWING" comment: two earlier collision-fixes renumbered
// migrations downward, and this exact class of collision has recurred on
// concurrent, independently-authored feature branches converging onto main —
// most recently 0013 (fix_ownership vs notification_settings) and 0014
// (projects vs registry_credentials), each pair authored minutes apart by
// separate work, neither aware of the other). This test is DB-less (a plain
// directory listing), so it runs on every `go test ./...`, not just the
// opt-in BEX_TEST_DB_URI path — the two prior incidents both shipped through
// review because nothing checked for the collision until a live database hit it.
//
// It cannot catch the other half of the class: a migration whose number is
// unique but BELOW one main already carries. A branch that rebases over a
// newer migration keeps its lower number, every fresh database (CI, dev-N)
// applies both in order, and a database already past the higher one skips the
// lower one for good (w4/701: 0283 landed after 0284 was live, and production
// never ran it). scripts/migration_order_guard.py refuses that in
// scripts/ship-gates.sh and backend-test.yml: a migration a push adds must
// number above every migration on its base.
func TestMigrationNumbersAreUnique(t *testing.T) {
	entries, err := migrationsFS.ReadDir("migrations")
	if err != nil {
		t.Fatalf("read embedded migrations: %v", err)
	}
	numberRE := regexp.MustCompile(`^(\d+)_`)
	seen := map[string]string{} // version -> the first filename that claimed it
	for _, e := range entries {
		// Each migration is a .up/.down PAIR sharing one version by design —
		// count the version once per migration, not once per file.
		if !strings.HasSuffix(e.Name(), ".up.sql") {
			continue
		}
		m := numberRE.FindStringSubmatch(e.Name())
		if m == nil {
			t.Errorf("migration file %q doesn't start with a NNNN_ version prefix", e.Name())
			continue
		}
		version := m[1]
		if first, dup := seen[version]; dup {
			t.Errorf("migration version %s is used by both %q and %q — renumber one (see 0012_audit_target.up.sql for why a silent skip is worse than this test failing)", version, first, e.Name())
			continue
		}
		seen[version] = e.Name()
	}
	if len(seen) == 0 {
		t.Fatal("no migration files found — the embed pattern or directory is broken")
	}
}

// TestAuditOriginReachesADatabaseThatSkipped0283 reproduces w4/701 on
// production's own history: it ran 0284_cron_minimum before
// 0283_audit_source_ip_user_agent reached main, recorded 284, and then
// Migrate() never ran 0283 (golang-migrate applies only versions above the
// recorded one). audit_events had no source_ip or user_agent, so every audit
// write and the audit log's only read failed. The database here gets that
// history in a throwaway database of its own (the shared one cannot move
// back), then the real Migrate() must leave a row recorded with its origin
// readable through the audit log.
func TestAuditOriginReachesADatabaseThatSkipped0283(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	dbURI := throwawayDatabase(t, ctx, uri)

	src, err := iofs.New(migrationsFS, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	m, err := migrate.NewWithSourceInstance("iofs", src, pgx5URL(dbURI))
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Migrate(282); err != nil {
		t.Fatalf("migrate to 0282: %v", err)
	}
	pool, err := pgxpool.New(ctx, dbURI)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	up0284, err := migrationsFS.ReadFile("migrations/0284_cron_minimum.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, string(up0284)); err != nil {
		t.Fatalf("apply 0284 ahead of 0283: %v", err)
	}
	if err := m.Force(284); err != nil {
		t.Fatalf("record version 284: %v", err)
	}
	if srcErr, dbErr := m.Close(); srcErr != nil || dbErr != nil {
		t.Fatalf("close migrate: %v, %v", srcErr, dbErr)
	}

	if err := Migrate(dbURI); err != nil {
		t.Fatalf("Migrate() past 284: %v", err)
	}
	st := &PGStore{Pool: pool}
	workspace := ids.New(ids.Workspace)
	if err := st.Record(ctx, core.AuditEvent{
		Caller: "kratos-a", CallerMethod: "session", Verb: core.AuditVerbViewEnvVarValues,
		Resource: core.WorkspaceObject(workspace), Target: core.ServiceTarget("srv-1"),
		Outcome: core.AuditAllowed, At: time.Now().UTC(), SourceIP: "198.51.100.23", UserAgent: "render-cli/2.27.0",
	}); err != nil {
		t.Fatalf("record an audit row after the repair: %v", err)
	}
	rows, err := st.ListAuditEvents(ctx, workspace, AuditFilter{})
	if err != nil {
		t.Fatalf("read the audit log after the repair: %v", err)
	}
	if len(rows) != 1 || rows[0].SourceIP != "198.51.100.23" || rows[0].UserAgent != "render-cli/2.27.0" {
		t.Fatalf("audit rows = %+v, want one from 198.51.100.23 / render-cli/2.27.0", rows)
	}
}

// throwawayDatabase creates an empty database beside the one uri names, drops
// it when t ends, and returns its URI.
func throwawayDatabase(t *testing.T, ctx context.Context, uri string) string {
	t.Helper()
	admin, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	raw := "bex_" + strings.ReplaceAll(ids.New(ids.Workspace), "-", "_")
	name := pgx.Identifier{raw}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create throwaway database: %v", err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
			t.Errorf("drop throwaway database: %v", err)
		}
	})
	u, err := url.Parse(uri)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + raw
	return u.String()
}

func TestBlueprintPathDefaultMigrationUsesCanonicalRenderFilename(t *testing.T) {
	up, err := migrationsFS.ReadFile("migrations/0068_blueprint_render_yaml_default.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(up), "ALTER COLUMN path SET DEFAULT 'render.yaml'") {
		t.Fatalf("Blueprint path migration = %q, want render.yaml default", up)
	}
	down, err := migrationsFS.ReadFile("migrations/0068_blueprint_render_yaml_default.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(down), "ALTER COLUMN path SET DEFAULT 'bex.yml'") {
		t.Fatalf("Blueprint path down migration = %q, want legacy default restoration", down)
	}
}

// TestCLITelemetryBexVersionMigrationAppliesAndRollsBack pins migration 0116
// in both directions: the column lands with a safe default so existing rows
// stay valid (an unmodified upstream CLI sends no header), and the down path
// removes it cleanly.
func TestCLITelemetryBexVersionMigrationAppliesAndRollsBack(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()

	up, err := migrationsFS.ReadFile("migrations/0116_cli_telemetry_bex_version.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	down, err := migrationsFS.ReadFile("migrations/0116_cli_telemetry_bex_version.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `
		CREATE SCHEMA migration_0116_bex_version;
		SET LOCAL search_path TO migration_0116_bex_version;
		CREATE TABLE cli_telemetry_events (id text PRIMARY KEY, cli_version text NOT NULL DEFAULT '');
		INSERT INTO cli_telemetry_events (id, cli_version) VALUES ('cte-pre', '2.27.0');
	`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply migration 0116: %v", err)
	}
	// A row written before the launcher ever sent the header must survive the
	// ALTER and read as unknown, not NULL.
	var existing string
	if err := tx.QueryRow(ctx, `SELECT bex_version FROM cli_telemetry_events WHERE id = 'cte-pre'`).Scan(&existing); err != nil {
		t.Fatalf("read back pre-existing row: %v", err)
	}
	if existing != "" {
		t.Errorf("pre-existing row bex_version = %q, want the empty default", existing)
	}
	if _, err := tx.Exec(ctx, string(down)); err != nil {
		t.Fatalf("roll back migration 0116: %v", err)
	}
	var stillThere bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_schema='migration_0116_bex_version'
			  AND table_name='cli_telemetry_events'
			  AND column_name='bex_version'
		)`).Scan(&stillThere); err != nil {
		t.Fatal(err)
	}
	if stillThere {
		t.Error("bex_version survived the down migration")
	}
}

// TestProductActivitySurfaceMigrationAppliesAndRollsBack pins migration 0117 in
// both directions: rows written before the column existed stay valid and read
// as unknown, the CHECK refuses anything outside the closed set, and the down
// path removes it cleanly.
func TestProductActivitySurfaceMigrationAppliesAndRollsBack(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()

	up, err := migrationsFS.ReadFile("migrations/0117_product_activity_surface.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	down, err := migrationsFS.ReadFile("migrations/0117_product_activity_surface.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `
		CREATE SCHEMA migration_0117_surface;
		SET LOCAL search_path TO migration_0117_surface;
		CREATE TABLE product_activity_events (source_key text PRIMARY KEY, resource_id text NOT NULL);
		INSERT INTO product_activity_events VALUES ('created:srv-legacy', 'srv-legacy');
		CREATE TABLE product_analytics_collection (singleton boolean PRIMARY KEY DEFAULT true);
		INSERT INTO product_analytics_collection DEFAULT VALUES;
	`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply migration 0117: %v", err)
	}
	var legacy string
	if err := tx.QueryRow(ctx, `SELECT surface FROM product_activity_events WHERE source_key='created:srv-legacy'`).Scan(&legacy); err != nil {
		t.Fatalf("read back the pre-existing row: %v", err)
	}
	if legacy != "unknown" {
		t.Errorf("legacy row surface = %q, want unknown — backfill predates collection and must not be guessed", legacy)
	}
	// The watermark is what lets the agent-share panel refuse to score a range
	// those legacy rows fall in, instead of quietly deflating it.
	var watermarked bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_schema='migration_0117_surface'
			  AND table_name='product_analytics_collection'
			  AND column_name='surface_started_at'
		)`).Scan(&watermarked); err != nil {
		t.Fatal(err)
	}
	if !watermarked {
		t.Error("surface_started_at watermark was not added")
	}
	// The closed set is enforced by the database, not only by the recorder. The
	// savepoint keeps the expected failure from poisoning the transaction the
	// down-migration check still needs.
	if _, err := tx.Exec(ctx, `SAVEPOINT check_probe`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO product_activity_events VALUES ('created:srv-bad', 'srv-bad', 'tenant-chosen')`); err == nil {
		t.Error("an out-of-set surface was accepted; the CHECK constraint is not enforcing the closed set")
	}
	if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT check_probe`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, string(down)); err != nil {
		t.Fatalf("roll back migration 0117: %v", err)
	}
	var stillThere bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_schema='migration_0117_surface'
			  AND table_name='product_activity_events'
			  AND column_name='surface'
		)`).Scan(&stillThere); err != nil {
		t.Fatal(err)
	}
	if stillThere {
		t.Error("surface survived the down migration")
	}
}

// TestProductActivityExtendedProductsMigrationAppliesAndRollsBack pins
// migration 0291 (ADR113 D7) in both directions: the up path admits agent
// sessions, automations and sandboxes and the 'automation' surface while still
// refusing anything outside the closed sets, and the down path drops the facts
// the older sets cannot hold before restoring them.
func TestProductActivityExtendedProductsMigrationAppliesAndRollsBack(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()
	up, err := migrationsFS.ReadFile("migrations/0291_product_activity_extended_products.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	down, err := migrationsFS.ReadFile("migrations/0291_product_activity_extended_products.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// The table as 0114, 0117 and 0188 left it, reduced to the columns the
	// constraints read.
	if _, err := tx.Exec(ctx, `
		CREATE SCHEMA migration_0291_products;
		SET LOCAL search_path TO migration_0291_products;
		CREATE TABLE product_activity_events (
			source_key text PRIMARY KEY,
			resource_type text NOT NULL CHECK (resource_type IN ('workspace', 'web_service', 'static_site', 'private_service', 'background_worker', 'cron_job', 'postgres', 'keyvalue', 'domain', 'build_source')),
			surface text NOT NULL DEFAULT 'unknown');
		ALTER TABLE product_activity_events ADD CONSTRAINT product_activity_events_surface_check
			CHECK (surface IN ('dashboard', 'cli', 'mcp', 'api', 'blueprint', 'unknown'));
		INSERT INTO product_activity_events VALUES ('created:srv-1', 'web_service', 'cli'), ('created:bld-1', 'build_source', 'dashboard');
	`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply migration 0291: %v", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO product_activity_events VALUES
		('created:ags-1', 'agent_session', 'cli'), ('created:ags-2', 'agent_session', 'automation'),
		('created:aut-1', 'agent_automation', 'dashboard'), ('created:sbx-1', 'sandbox', 'mcp'),
		('created:srv-3', 'web_service', 'automation')`); err != nil {
		t.Fatalf("the extended products were refused after 0291: %v", err)
	}
	for _, probe := range []string{
		`INSERT INTO product_activity_events VALUES ('created:x-1', 'tenant-chosen', 'cli')`,
		`INSERT INTO product_activity_events VALUES ('created:x-2', 'sandbox', 'tenant-chosen')`,
	} {
		if _, err := tx.Exec(ctx, `SAVEPOINT check_probe`); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, probe); err == nil {
			t.Errorf("accepted outside the closed sets: %s", probe)
		}
		if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT check_probe`); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := tx.Exec(ctx, string(down)); err != nil {
		t.Fatalf("roll back migration 0291: %v", err)
	}
	var kept string
	if err := tx.QueryRow(ctx, `SELECT string_agg(source_key || '=' || surface, ' ' ORDER BY source_key) FROM product_activity_events`).Scan(&kept); err != nil {
		t.Fatal(err)
	}
	// Only the hosting facts survive, and one the older surface set cannot
	// name reads as the honest unknown rather than blocking the rollback.
	if kept != "created:bld-1=dashboard created:srv-1=cli created:srv-3=unknown" {
		t.Errorf("rows after the down migration = %q, want the hosting facts with automation read as unknown", kept)
	}
	if _, err := tx.Exec(ctx, `SAVEPOINT down_probe`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO product_activity_events VALUES ('created:sbx-2', 'sandbox', 'cli')`); err == nil {
		t.Error("a sandbox fact was accepted after the down migration")
	}
	if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT down_probe`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO product_activity_events VALUES ('created:srv-2', 'web_service', 'automation')`); err == nil {
		t.Error("the automation surface was accepted after the down migration")
	}
}

// TestClosedDeployPreDeploySettledMigration pins migration 0142 (w5/m114):
// rows closed while their pre-deploy step still read 'running' settle by the
// deploy's own outcome, open rows keep theirs, the CHECK then refuses a closed
// row that claims a running step, and the down path removes only the CHECK.
func TestClosedDeployPreDeploySettledMigration(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()
	up, err := migrationsFS.ReadFile("migrations/0142_closed_deploy_pre_deploy_settled.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	down, err := migrationsFS.ReadFile("migrations/0142_closed_deploy_pre_deploy_settled.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `
		CREATE SCHEMA migration_0142_pre_deploy_settled;
		SET LOCAL search_path TO migration_0142_pre_deploy_settled;
		CREATE TABLE deploys (
			id text PRIMARY KEY,
			status text NOT NULL,
			pre_deploy_status text NOT NULL DEFAULT '',
			finished_at timestamptz
		);
		-- Stands in for 0114's analytics trigger, recording what it would replay.
		CREATE TABLE replayed (id text NOT NULL);
		CREATE FUNCTION record_replay() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN INSERT INTO replayed VALUES (NEW.id); RETURN NEW; END $$;
		CREATE TRIGGER product_deploy_event AFTER INSERT OR UPDATE ON deploys
			FOR EACH ROW EXECUTE FUNCTION record_replay();
		INSERT INTO deploys (id, status, pre_deploy_status, finished_at) VALUES
			('dep-live', 'live', 'running', now()),
			('dep-deactivated', 'deactivated', 'running', now()),
			('dep-gate', 'pre_deploy_failed', 'running', now()),
			('dep-gate-w4-187', 'pre_deploy_failed', 'canceled', now()),
			('dep-canceled', 'canceled', 'running', now()),
			('dep-update-failed', 'update_failed', 'running', now()),
			('dep-settled', 'update_failed', 'failed', now()),
			('dep-open', 'pre_deploy_in_progress', 'running', NULL);
		TRUNCATE replayed;
	`); err != nil {
		t.Fatalf("prepare pre-0142 deploys: %v", err)
	}
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply migration 0142 over violating rows: %v", err)
	}
	var replayed int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM replayed`).Scan(&replayed); err != nil {
		t.Fatal(err)
	}
	if replayed != 0 {
		t.Errorf("the backfill fired the analytics trigger %d times; it would resurrect purged events", replayed)
	}
	want := map[string]string{
		"dep-live": "succeeded", "dep-deactivated": "succeeded", "dep-gate": "failed", "dep-gate-w4-187": "failed",
		"dep-canceled": "canceled", "dep-update-failed": "canceled", "dep-settled": "failed", "dep-open": "running",
	}
	for id, status := range want {
		var got string
		if err := tx.QueryRow(ctx, `SELECT pre_deploy_status FROM deploys WHERE id = $1`, id).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != status {
			t.Errorf("%s pre_deploy_status = %q, want %q", id, got, status)
		}
	}
	if _, err := tx.Exec(ctx, `SAVEPOINT violating`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO deploys (id, status, pre_deploy_status, finished_at) VALUES ('dep-bad', 'canceled', 'running', now())`); err == nil {
		t.Fatal("a closed deploy with a running pre-deploy step was accepted")
	}
	if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT violating`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO deploys (id, status) VALUES ('dep-after', 'created')`); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM replayed WHERE id = 'dep-after'`).Scan(&replayed); err != nil || replayed != 1 {
		t.Fatalf("analytics trigger after the migration fired %d times (err %v), want it re-enabled", replayed, err)
	}
	if _, err := tx.Exec(ctx, string(down)); err != nil {
		t.Fatalf("roll back migration 0142: %v", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO deploys (id, status, pre_deploy_status, finished_at) VALUES ('dep-old-binary', 'canceled', 'running', now())`); err != nil {
		t.Fatalf("down migration left the CHECK in place: %v", err)
	}
}

// Migration 0377 (w1/232) rewrites a suspend's cancel stored before to
// Render's sentence, the one bex-api writes now, without replaying the
// analytics trigger, and leaves every other cancel_reason as it was. Its down
// puts the old sentence back for a bex-api older than it.
func TestSuspendCancelReasonMigrationRewritesTheOldSentence(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()
	up, err := migrationsFS.ReadFile("migrations/0377_suspend_cancel_reason.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	down, err := migrationsFS.ReadFile("migrations/0377_suspend_cancel_reason.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `
		CREATE SCHEMA migration_0377_suspend_cancel_reason;
		SET LOCAL search_path TO migration_0377_suspend_cancel_reason;
		CREATE TABLE deploys (id text PRIMARY KEY, cancel_reason text NOT NULL DEFAULT '');
		-- Stands in for 0114's analytics trigger, recording what it would replay.
		CREATE TABLE replayed (id text NOT NULL);
		CREATE FUNCTION record_replay() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN INSERT INTO replayed VALUES (NEW.id); RETURN NEW; END $$;
		CREATE TRIGGER product_deploy_event AFTER INSERT OR UPDATE ON deploys
			FOR EACH ROW EXECUTE FUNCTION record_replay();
	`); err != nil {
		t.Fatalf("prepare pre-0377 deploys: %v", err)
	}
	stored := map[string]string{
		"dep-suspended": appv1alpha1.LegacyCanceledSuspendedReason,
		"dep-current":   suspendCancelReason,
		"dep-supersede": "Superseded by dep-newer",
		"dep-user":      "",
		"dep-extended":  appv1alpha1.LegacyCanceledSuspendedReason + " twice",
	}
	for id, reason := range stored {
		if _, err := tx.Exec(ctx, `INSERT INTO deploys (id, cancel_reason) VALUES ($1, $2)`, id, reason); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := tx.Exec(ctx, `TRUNCATE replayed`); err != nil {
		t.Fatal(err)
	}
	read := func(want map[string]string) {
		t.Helper()
		for id, reason := range want {
			var got string
			if err := tx.QueryRow(ctx, `SELECT cancel_reason FROM deploys WHERE id = $1`, id).Scan(&got); err != nil {
				t.Fatal(err)
			}
			if got != reason {
				t.Errorf("%s cancel_reason = %q, want %q", id, got, reason)
			}
		}
	}
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply migration 0377: %v", err)
	}
	migrated := maps.Clone(stored)
	migrated["dep-suspended"] = suspendCancelReason
	read(migrated)
	var replayed int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM replayed`).Scan(&replayed); err != nil {
		t.Fatal(err)
	}
	if replayed != 0 {
		t.Errorf("the rewrite fired the analytics trigger %d times; it would resurrect purged events", replayed)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO deploys (id) VALUES ('dep-after')`); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM replayed WHERE id = 'dep-after'`).Scan(&replayed); err != nil || replayed != 1 {
		t.Fatalf("analytics trigger after the migration fired %d times (err %v), want it re-enabled", replayed, err)
	}
	if _, err := tx.Exec(ctx, string(down)); err != nil {
		t.Fatalf("roll back migration 0377: %v", err)
	}
	rolledBack := maps.Clone(stored)
	rolledBack["dep-current"] = appv1alpha1.LegacyCanceledSuspendedReason
	read(rolledBack)
}

// TestFreeStorageTierBackfillMigration pins migration 0171 (w4/431):
// October's untiered storage rows take the same hour's instance tier;
// September rows, rows with no instance row or two (a mid-hour plan change),
// and rows whose tiered twin already exists stay untiered.
func TestFreeStorageTierBackfillMigration(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()

	sql, err := migrationsFS.ReadFile("migrations/0171_free_storage_tier_backfill.up.sql")
	if err != nil {
		t.Fatalf("read migration: %v", err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `
		CREATE SCHEMA migration_0171_free_storage_tier;
		SET LOCAL search_path TO migration_0171_free_storage_tier;
		CREATE TABLE usage_hourly (
			workspace_id text NOT NULL,
			resource_kind text NOT NULL,
			service_id text NOT NULL,
			kind text NOT NULL,
			tier text NOT NULL DEFAULT '',
			window_start timestamptz NOT NULL,
			quantity bigint NOT NULL DEFAULT 0,
			PRIMARY KEY (resource_kind, service_id, kind, tier, window_start)
		);
		INSERT INTO usage_hourly (workspace_id, resource_kind, service_id, kind, tier, window_start, quantity) VALUES
			('tea-1', 'postgres', 'dpg-free', 'instance_seconds', 'free', '2026-10-27T10:00:00Z', 3600),
			('tea-1', 'postgres', 'dpg-free', 'storage_gb_seconds', '', '2026-10-27T10:00:00Z', 100),
			('tea-1', 'keyvalue', 'red-free', 'instance_seconds', 'free', '2026-10-27T10:00:00Z', 3600),
			('tea-1', 'keyvalue', 'red-free', 'storage_gb_seconds', '', '2026-10-27T10:00:00Z', 100),
			('tea-1', 'postgres', 'dpg-paid', 'instance_seconds', 'basic-256mb', '2026-10-27T10:00:00Z', 3600),
			('tea-1', 'postgres', 'dpg-paid', 'storage_gb_seconds', '', '2026-10-27T10:00:00Z', 100),
			('tea-1', 'postgres', 'dpg-free', 'instance_seconds', 'free', '2026-09-27T10:00:00Z', 3600),
			('tea-1', 'postgres', 'dpg-free', 'storage_gb_seconds', '', '2026-09-27T10:00:00Z', 100),
			('tea-1', 'postgres', 'dpg-gap', 'storage_gb_seconds', '', '2026-10-27T10:00:00Z', 100),
			('tea-1', 'postgres', 'dpg-both', 'instance_seconds', 'free', '2026-10-27T10:00:00Z', 3600),
			('tea-1', 'postgres', 'dpg-both', 'storage_gb_seconds', 'free', '2026-10-27T10:00:00Z', 50),
			('tea-1', 'postgres', 'dpg-both', 'storage_gb_seconds', '', '2026-10-27T10:00:00Z', 100),
			('tea-1', 'postgres', 'dpg-moved', 'instance_seconds', 'free', '2026-10-27T10:00:00Z', 1800),
			('tea-1', 'postgres', 'dpg-moved', 'instance_seconds', 'basic-256mb', '2026-10-27T10:00:00Z', 1800),
			('tea-1', 'postgres', 'dpg-moved', 'storage_gb_seconds', '', '2026-10-27T10:00:00Z', 100);
	`); err != nil {
		t.Fatalf("prepare usage rows: %v", err)
	}
	if _, err := tx.Exec(ctx, string(sql)); err != nil {
		t.Fatalf("migration 0171: %v", err)
	}

	for _, c := range []struct {
		resourceKind, serviceID, window, want string
	}{
		{"postgres", "dpg-free", "2026-10-27T10:00:00Z", "free"},
		{"keyvalue", "red-free", "2026-10-27T10:00:00Z", "free"},
		{"postgres", "dpg-paid", "2026-10-27T10:00:00Z", "basic-256mb"},
		{"postgres", "dpg-free", "2026-09-27T10:00:00Z", ""},
		{"postgres", "dpg-gap", "2026-10-27T10:00:00Z", ""},
		{"postgres", "dpg-moved", "2026-10-27T10:00:00Z", ""},
	} {
		var tier string
		if err := tx.QueryRow(ctx, `SELECT tier FROM usage_hourly WHERE resource_kind = $1 AND service_id = $2 AND kind = 'storage_gb_seconds' AND window_start = $3`,
			c.resourceKind, c.serviceID, c.window).Scan(&tier); err != nil {
			t.Fatalf("%s %s %s: %v", c.resourceKind, c.serviceID, c.window, err)
		}
		if tier != c.want {
			t.Errorf("%s %s %s storage tier = %q, want %q", c.resourceKind, c.serviceID, c.window, tier, c.want)
		}
	}
	var untiered int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM usage_hourly WHERE service_id = 'dpg-both' AND kind = 'storage_gb_seconds' AND tier = ''`).Scan(&untiered); err != nil {
		t.Fatal(err)
	}
	if untiered != 1 {
		t.Errorf("dpg-both untiered storage rows = %d, want 1 (the tiered twin blocks the re-key)", untiered)
	}
}
