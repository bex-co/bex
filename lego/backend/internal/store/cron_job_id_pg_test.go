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
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestCreateAppMintsCronJobPrefixAndMigration0418PG pins w35/m936 against real
// Postgres: CreateApp mints crn- for cron_job and srv- for other types,
// push_notifications accepts crn- service rows (and rejects malformed ones),
// and the audit-event index trigger indexes service:crn-... targets cleanly.
func TestCreateAppMintsCronJobPrefixAndMigration0418PG(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	if err := Migrate(uri); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	pg := NewPGStore(pool)

	ws, err := pg.CreateWorkspace(ctx, "crn-id-"+ids.New(ids.Owner), PlanHobby, "crn-id-owner")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM tenants WHERE id = $1`, ws.ID)
	})

	cron, err := pg.CreateApp(ctx, App{
		TenantID: ws.ID,
		Name:     "nightly-" + strings.TrimPrefix(ids.New(ids.Owner), "own-")[:6],
		Type:     appv1alpha1.TypeCronJob,
		Image:    "busybox:1.37",
		Tier:     "starter",
	})
	if err != nil {
		t.Fatalf("CreateApp(cron_job): %v", err)
	}
	if !ids.Is(ids.CronJob, cron.ID) {
		t.Fatalf("cron.ID = %q, want valid crn-<xid>", cron.ID)
	}

	web, err := pg.CreateApp(ctx, App{
		TenantID: ws.ID,
		Name:     "web-" + strings.TrimPrefix(ids.New(ids.Owner), "own-")[:6],
		Type:     appv1alpha1.TypeWebService,
		Image:    "nginx:1",
		Tier:     "free",
	})
	if err != nil {
		t.Fatalf("CreateApp(web_service): %v", err)
	}
	if !ids.Is(ids.Service, web.ID) {
		t.Fatalf("web.ID = %q, want valid srv-<xid>", web.ID)
	}

	// Migration 0418: push_notifications accepts crn- under resource_kind='service'.
	now := time.Now().UTC().Truncate(time.Microsecond)
	notif := validPushNotificationForTest(ws.ID, "crn-id-owner", cron.ID, now)
	notif.EventType = "cron_failed"
	if err := ValidatePushNotification(notif); err != nil {
		t.Fatalf("ValidatePushNotification(crn-): %v", err)
	}
	if err := pg.EnqueuePushNotifications(ctx, []PushNotificationBatchItem{{Notification: notif}}, now, notif.SourceEventKey); err != nil {
		t.Fatalf("EnqueuePushNotifications(crn-): %v", err)
	}

	// Migration 0418: audit event with target "service:<crn-id>" indexes cleanly
	// into service_event_index once via immutable_match, and is excluded from
	// legacy_match so a crn- target can never spuriously match another app whose
	// name equals that crn- id.
	auditID := ids.New(ids.Audit)
	if _, err := pool.Exec(ctx, `
		INSERT INTO audit_events (id, at, actor_subject, auth_method, workspace_id, verb, resource, target, outcome)
		VALUES ($1, $2, 'crn-id-owner', 'session', $3, 'apps.Suspend', $4, $5, 'allowed')`,
		auditID, now, ws.ID, "workspace:"+ws.ID, "service:"+cron.ID); err != nil {
		t.Fatalf("insert audit_event for crn-: %v", err)
	}
	var indexed int
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM service_event_index
		WHERE workspace_id = $1 AND source = 'audit' AND source_row_id = $2 AND app_id = $3`,
		ws.ID, auditID, cron.ID).Scan(&indexed); err != nil {
		t.Fatal(err)
	}
	if indexed != 1 {
		t.Fatalf("service_event_index rows for %s = %d, want 1", cron.ID, indexed)
	}

	otherCronID := ids.New(ids.CronJob)
	decoy, err := pg.CreateApp(ctx, App{
		TenantID: ws.ID,
		Name:     otherCronID,
		Type:     appv1alpha1.TypeWebService,
		Image:    "nginx:1",
		Tier:     "free",
	})
	if err != nil {
		t.Fatalf("CreateApp(decoy named %s): %v", otherCronID, err)
	}
	spuriousAuditID := ids.New(ids.Audit)
	if _, err := pool.Exec(ctx, `
		INSERT INTO audit_events (id, at, actor_subject, auth_method, workspace_id, verb, resource, target, outcome)
		VALUES ($1, $2, 'crn-id-owner', 'session', $3, 'apps.Suspend', $4, $5, 'allowed')`,
		spuriousAuditID, now.Add(time.Second), ws.ID, "workspace:"+ws.ID, "service:"+otherCronID); err != nil {
		t.Fatalf("insert audit_event for deleted crn- target: %v", err)
	}
	var decoyIndexed int
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM service_event_index
		WHERE workspace_id = $1 AND source = 'audit' AND source_row_id = $2 AND app_id = $3`,
		ws.ID, spuriousAuditID, decoy.ID).Scan(&decoyIndexed); err != nil {
		t.Fatal(err)
	}
	if decoyIndexed != 0 {
		t.Fatalf("legacy_match indexed service:%s onto decoy app %s (%d rows), want 0", otherCronID, decoy.ID, decoyIndexed)
	}
}

// TestMigration0418CronJobServiceIDsUpDown exercises 0418 up and down inside an
// isolated schema transaction so push_notifications accepts crn- after up,
// still refuses malformed/wrong-kind ids, and rolls back cleanly.
func TestMigration0418CronJobServiceIDsUpDown(t *testing.T) {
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

	up, err := migrationsFS.ReadFile("migrations/0418_cron_job_service_ids.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	down, err := migrationsFS.ReadFile("migrations/0418_cron_job_service_ids.down.sql")
	if err != nil {
		t.Fatal(err)
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
		CREATE SCHEMA migration_0418_cron_ids;
		SET LOCAL search_path TO migration_0418_cron_ids;
		CREATE TABLE push_notifications (
			event_type    text NOT NULL,
			resource_kind text NOT NULL,
			resource_id   text NOT NULL,
			deep_link     text NOT NULL,
			CONSTRAINT push_notifications_resource_check
				CHECK (
					(resource_kind = 'service' AND resource_id ~ '^srv-[0-9a-v]{20}$')
					OR (resource_kind = 'agentSession' AND resource_id ~ '^ags-[0-9a-v]{20}$')
					OR (resource_kind = 'agentAutomation' AND resource_id ~ '^aut-[0-9a-v]{20}$')
					OR (resource_kind = 'database' AND resource_id ~ '^dpg-[0-9a-v]{20}$')
					OR (resource_kind = 'keyValue' AND resource_id ~ '^red-[0-9a-v]{20}$')
				),
			CONSTRAINT push_notifications_deep_link_check
				CHECK (
					(resource_kind = 'service' AND deep_link = '/services/' || resource_id)
					OR (resource_kind = 'agentSession' AND deep_link = '/sessions/' || resource_id)
					OR (resource_kind = 'agentAutomation' AND deep_link = '/automations/' || resource_id)
					OR (resource_kind = 'database' AND deep_link = '/databases/' || resource_id)
					OR (resource_kind = 'keyValue' AND deep_link = '/key-values/' || resource_id)
				)
		);
	`); err != nil {
		t.Fatal(err)
	}

	rejects := func(name, stmt string) {
		t.Helper()
		if _, err := tx.Exec(ctx, `SAVEPOINT probe`); err != nil {
			t.Fatal(err)
		}
		_, err := tx.Exec(ctx, stmt)
		if _, rbErr := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT probe`); rbErr != nil {
			t.Fatal(rbErr)
		}
		if err == nil {
			t.Fatalf("%s was accepted, want CHECK rejection", name)
		}
	}

	const insertCron = `INSERT INTO push_notifications VALUES ('cron_failed', 'service', 'crn-d0ibji4funbc73fd4h30', '/services/crn-d0ibji4funbc73fd4h30')`
	const insertSrv = `INSERT INTO push_notifications VALUES ('deploy_failed', 'service', 'srv-c185th5c2rvvnhbfiltg', '/services/srv-c185th5c2rvvnhbfiltg')`
	const insertBadCron = `INSERT INTO push_notifications VALUES ('cron_failed', 'service', 'crn-short', '/services/crn-short')`

	rejects("crn before 0418", insertCron)

	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply 0418 up: %v", err)
	}
	if _, err := tx.Exec(ctx, insertCron); err != nil {
		t.Fatalf("crn rejected after 0418 up: %v", err)
	}
	if _, err := tx.Exec(ctx, insertSrv); err != nil {
		t.Fatalf("srv rejected after 0418 up: %v", err)
	}
	rejects("short crn after 0418 up", insertBadCron)

	if _, err := tx.Exec(ctx, string(down)); err != nil {
		t.Fatalf("apply 0418 down: %v", err)
	}
	rejects("crn after 0418 down", insertCron)
	if _, err := tx.Exec(ctx, insertSrv); err != nil {
		t.Fatalf("srv rejected after 0418 down: %v", err)
	}
}
