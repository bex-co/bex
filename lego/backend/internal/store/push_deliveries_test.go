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
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

func validPushNotificationForTest(tenantID, subject, serviceID string, at time.Time) PushNotification {
	return PushNotification{
		TenantID: tenantID, Subject: subject, SourceEventKey: "dep-test:ended",
		EventID:   ids.Derive(ids.Event, tenantID, subject, "dep-test:ended"),
		EventType: "deploy_failed", Title: "Deploy failed", Body: "api deploy failed.",
		Urgency: "important", ResourceKind: "service", ResourceID: serviceID,
		DeepLink: "/services/" + serviceID, OccurredAt: at, DeliverAt: at,
	}
}

func TestValidatePushNotificationFailsClosed(t *testing.T) {
	now := time.Date(2026, time.August, 3, 12, 0, 0, 0, time.UTC)
	valid := validPushNotificationForTest(
		"tea-c185th5c2rvvnhbfiltg", "alice", "srv-c185th5c2rvvnhbfiltg", now,
	)
	if err := ValidatePushNotification(valid); err != nil {
		t.Fatalf("valid notification: %v", err)
	}
	// Cron jobs with Render's crn- prefix (w35/m936) pass service push rules too.
	cronNotif := validPushNotificationForTest(
		"tea-c185th5c2rvvnhbfiltg", "alice", "crn-d0ibji4funbc73fd4h30", now,
	)
	cronNotif.EventType = "cron_failed"
	if err := ValidatePushNotification(cronNotif); err != nil {
		t.Fatalf("valid crn- cron_failed notification: %v", err)
	}
	tests := []struct {
		name   string
		mutate func(*PushNotification)
	}{
		{"unknown event", func(n *PushNotification) { n.EventType = "workspace_deleted" }},
		{"non opaque resource", func(n *PushNotification) { n.ResourceID = "acme-api" }},
		{"short crn resource", func(n *PushNotification) { n.ResourceID = "crn-short"; n.DeepLink = "/services/crn-short" }},
		{"external route", func(n *PushNotification) { n.DeepLink = "https://example.com" }},
		{"wrong route target", func(n *PushNotification) { n.DeepLink = "/services/srv-other" }},
		{"empty body", func(n *PushNotification) { n.Body = "" }},
		{"zero delivery time", func(n *PushNotification) { n.DeliverAt = time.Time{} }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			notification := valid
			test.mutate(&notification)
			if err := ValidatePushNotification(notification); err == nil {
				t.Fatal("invalid notification was accepted")
			}
		})
	}
}

func TestDuePushDeliveryJSONRedactsToken(t *testing.T) {
	delivery := DuePushDelivery{Token: "secret-device-capability", Provider: "expo"}
	encoded, err := json.Marshal(delivery)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), delivery.Token) {
		t.Fatalf("delivery JSON leaked token: %s", encoded)
	}
}

func TestPushDeliveryMigrationSeparatesTokenFromLogicalPayload(t *testing.T) {
	sql, err := migrationsFS.ReadFile("migrations/0063_push_deliveries.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	text := string(sql)
	logicalStart := strings.Index(text, "CREATE TABLE push_notifications")
	deliveryStart := strings.Index(text, "CREATE TABLE push_deliveries")
	if logicalStart < 0 || deliveryStart < logicalStart {
		t.Fatal("push notification/delivery tables missing")
	}
	logicalDDL := text[logicalStart:deliveryStart]
	if strings.Contains(logicalDDL, " token") || strings.Contains(logicalDDL, "endpoint") {
		t.Fatal("logical notification schema contains destination capability material")
	}
	for _, contract := range []string{
		"PRIMARY KEY (tenant_id, subject, source_event_key)",
		"PRIMARY KEY (tenant_id, subject, device_id, source_event_key)",
		"CREATE TABLE push_watermark",
		"deep_link = '/services/' || resource_id",
		"read_at         timestamptz",
		"attempt_count   integer NOT NULL DEFAULT 0",
		"provider_ticket_id text NOT NULL DEFAULT ''",
		"accepted_token_digest text NOT NULL DEFAULT ''",
		"receipt_due_at  timestamptz",
		"ambiguous_at    timestamptz",
	} {
		if !strings.Contains(text, contract) {
			t.Errorf("migration missing %q", contract)
		}
	}
}

func TestPGStorePushDeliveryQueue(t *testing.T) {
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
	t.Cleanup(pool.Close)
	store := NewPGStore(pool)
	stamp := fmt.Sprintf("%d", time.Now().UnixNano())
	subject := "push-queue-" + stamp
	tenant, err := store.CreateWorkspace(ctx, "push-queue-"+stamp, PlanHobby, subject)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.DeleteTenant(context.Background(), tenant.ID) })
	app, err := store.CreateApp(ctx, App{
		TenantID: tenant.ID, Name: "api", Image: "traefik/whoami", Branch: "main",
		Port: 80, Replicas: 1, Tier: "starter",
	})
	if err != nil {
		t.Fatal(err)
	}
	tokens := []string{"ExponentPushToken[queue-a-" + stamp + "]", "ExponentPushToken[queue-b-" + stamp + "]"}
	for index, token := range tokens {
		if _, err := store.UpsertDevicePushSubscription(ctx, DevicePushSubscription{
			TenantID: tenant.ID, Subject: subject, DeviceID: fmt.Sprintf("device-%d", index), SessionID: "session-subject",
			Provider: "expo", Platform: "ios", Token: token,
		}); err != nil {
			t.Fatal(err)
		}
	}
	recipients, err := store.ListPushRecipients(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var own []PushRecipient
	for _, recipient := range recipients {
		if recipient.TenantID == tenant.ID && recipient.Subject == subject {
			own = append(own, recipient)
		}
	}
	if len(own) != 2 || own[0].Token == "" || own[0].Role != "admin" {
		t.Fatalf("recipient rows = %+v, want one for each device", own)
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	cursor, _, err := store.EnsurePushWatermark(ctx, now.Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if !now.After(cursor) {
		now = cursor.Add(time.Microsecond)
	}
	item := PushNotificationBatchItem{
		Notification: validPushNotificationForTest(tenant.ID, subject, app.ID, now),
		DeviceIDs:    []string{"device-0", "device-1"},
	}
	enqueueTogether := func(batches ...[]PushNotificationBatchItem) {
		t.Helper()
		start := make(chan struct{})
		var wait sync.WaitGroup
		errs := make([]error, len(batches))
		for i, batch := range batches {
			wait.Go(func() {
				<-start
				errs[i] = store.EnqueuePushNotifications(ctx, batch, now, batch[len(batch)-1].Notification.SourceEventKey)
			})
		}
		close(start)
		wait.Wait()
		for i, err := range errs {
			if err != nil {
				t.Fatalf("concurrent enqueue %d: %v", i, err)
			}
		}
	}
	checkCounts := func(want int) {
		t.Helper()
		var logical, deliveries int
		if err := pool.QueryRow(ctx, `SELECT
				(SELECT count(*) FROM push_notifications WHERE tenant_id = $1 AND subject = $2),
				(SELECT count(*) FROM push_deliveries WHERE tenant_id = $1 AND subject = $2)`,
			tenant.ID, subject).Scan(&logical, &deliveries); err != nil {
			t.Fatal(err)
		}
		if logical != want || deliveries != 2*want {
			t.Fatalf("logical=%d deliveries=%d, want %d/%d", logical, deliveries, want, 2*want)
		}
	}
	single := []PushNotificationBatchItem{item}
	enqueueTogether(single, single)
	checkCounts(1)

	unread, err := store.CountUnreadPushNotifications(ctx, tenant.ID, subject, nil)
	if err != nil || unread != 1 {
		t.Fatalf("unread=%d error=%v, want 1", unread, err)
	}
	inbox, err := store.ListOwnPushNotifications(ctx, tenant.ID, subject, 10, nil)
	if err != nil || len(inbox) != 1 || inbox[0].EventID != item.Notification.EventID || inbox[0].ReadAt != nil {
		t.Fatalf("own inbox=%+v error=%v", inbox, err)
	}
	// The destination-gated exclusion (w6/m137) filters list and count
	// identically in SQL; an unrelated exclusion filters nothing.
	if rows, err := store.ListOwnPushNotifications(ctx, tenant.ID, subject, 10, []string{item.Notification.EventType}); err != nil || len(rows) != 0 {
		t.Fatalf("excluded-event list=%+v error=%v, want empty", rows, err)
	}
	if n, err := store.CountUnreadPushNotifications(ctx, tenant.ID, subject, []string{item.Notification.EventType}); err != nil || n != 0 {
		t.Fatalf("excluded-event unread=%d error=%v, want 0", n, err)
	}
	if rows, err := store.ListOwnPushNotifications(ctx, tenant.ID, subject, 10, []string{"agent_needs_decision"}); err != nil || len(rows) != 1 {
		t.Fatalf("unrelated exclusion list=%+v error=%v, want the row back", rows, err)
	}
	if changed, err := store.MarkOwnPushNotificationRead(ctx, tenant.ID, subject+"-foreign", item.Notification.EventID, now); err != nil || changed {
		t.Fatalf("foreign read changed=%v error=%v", changed, err)
	}
	if changed, err := store.MarkOwnPushNotificationRead(ctx, tenant.ID, subject, "evt-00000000000000000000", now); err != nil || changed {
		t.Fatalf("unknown read changed=%v error=%v", changed, err)
	}
	readAt := now.Add(time.Second)
	if changed, err := store.MarkOwnPushNotificationRead(ctx, tenant.ID, subject, item.Notification.EventID, readAt); err != nil || !changed {
		t.Fatalf("own read changed=%v error=%v", changed, err)
	}
	// Repeated acknowledgement is successful but cannot rewrite the first read.
	if changed, err := store.MarkOwnPushNotificationRead(ctx, tenant.ID, subject, item.Notification.EventID, readAt.Add(time.Hour)); err != nil || !changed {
		t.Fatalf("repeat read changed=%v error=%v", changed, err)
	}
	inbox, err = store.ListOwnPushNotifications(ctx, tenant.ID, subject, 10, nil)
	if err != nil || len(inbox) != 1 || inbox[0].ReadAt == nil || !inbox[0].ReadAt.Equal(readAt) {
		t.Fatalf("read inbox=%+v error=%v", inbox, err)
	}
	unread, err = store.CountUnreadPushNotifications(ctx, tenant.ID, subject, nil)
	if err != nil || unread != 0 {
		t.Fatalf("unread=%d error=%v, want 0", unread, err)
	}

	// Two replicas lease disjoint device rows.
	claimed := make([][]DuePushDelivery, 2)
	errors := make([]error, 2)
	start := make(chan struct{})
	var wait sync.WaitGroup
	for index := range claimed {
		wait.Add(1)
		go func(index int) {
			defer wait.Done()
			<-start
			claimed[index], errors[index] = store.ClaimDuePushDeliveries(ctx, now, now.Add(time.Minute), 10)
		}(index)
	}
	close(start)
	wait.Wait()
	if errors[0] != nil || errors[1] != nil || len(claimed[0])+len(claimed[1]) != 2 {
		t.Fatalf("concurrent claims lengths=%d/%d errors=%v", len(claimed[0]), len(claimed[1]), errors)
	}
	seenDevices := map[string]bool{}
	for _, batch := range claimed {
		for _, delivery := range batch {
			if seenDevices[delivery.DeviceID] || delivery.Token == "" {
				t.Fatalf("duplicate/redacted internal claim = %+v", delivery)
			}
			seenDevices[delivery.DeviceID] = true
			if changed, err := store.ReleasePushDelivery(ctx, delivery, now); err != nil || !changed {
				t.Fatalf("release changed=%v error=%v", changed, err)
			}
		}
	}

	// Restart-style reclaim sees both pending rows; provider acceptance closes
	// exactly one while the other remains retryable.
	reclaimed, err := store.ClaimDuePushDeliveries(ctx, now, now.Add(2*time.Minute), 10)
	if err != nil || len(reclaimed) != 2 {
		t.Fatalf("reclaim = %+v error=%v", reclaimed, err)
	}
	if changed, err := store.AcceptPushDelivery(ctx, reclaimed[0], "ticket-one", now, now.Add(15*time.Minute)); err != nil || !changed {
		t.Fatalf("accept changed=%v error=%v", changed, err)
	}
	// A token rotation after acceptance must not let a later invalid receipt
	// revoke the replacement capability.
	replacementToken := "ExponentPushToken[replacement-" + stamp + "]"
	if _, err := store.UpsertDevicePushSubscription(ctx, DevicePushSubscription{
		TenantID: tenant.ID, Subject: subject, DeviceID: reclaimed[0].DeviceID, SessionID: "session-replacement",
		Provider: "expo", Platform: "ios", Token: replacementToken,
	}); err != nil {
		t.Fatal(err)
	}
	receiptClaims, err := store.ClaimDuePushReceipts(ctx, now.Add(15*time.Minute), now.Add(16*time.Minute), 10)
	if err != nil || len(receiptClaims) != 1 || receiptClaims[0].TokenDigest == "" {
		t.Fatalf("receipt claims=%+v error=%v", receiptClaims, err)
	}
	if changed, err := store.RevokeExactPushSubscription(ctx, receiptClaims[0]); err != nil || changed {
		t.Fatalf("rotated token revoke changed=%v error=%v", changed, err)
	}
	if changed, err := store.RecordPushReceipt(ctx, receiptClaims[0], "", now.Add(15*time.Minute), now.Add(15*time.Minute), true, false, false); err != nil || !changed {
		t.Fatalf("record delivered changed=%v error=%v", changed, err)
	}
	if changed, err := store.ReleasePushDelivery(ctx, reclaimed[1], now); err != nil || !changed {
		t.Fatalf("release second changed=%v error=%v", changed, err)
	}
	remaining, err := store.ClaimDuePushDeliveries(ctx, now, now.Add(3*time.Minute), 10)
	if err != nil || len(remaining) != 1 || remaining[0].DeviceID != reclaimed[1].DeviceID {
		t.Fatalf("remaining retryable = %+v error=%v", remaining, err)
	}

	// Replicas can see the same page or a partially overlapping page, with
	// recipients and devices in different orders. Race fresh keys each time.
	for round := range 3 {
		event := func(name string) PushNotificationBatchItem {
			n := item.Notification
			n.SourceEventKey = fmt.Sprintf("overlap-%d-%s", round, name)
			n.EventID = ids.Derive(ids.Event, tenant.ID, subject, n.SourceEventKey)
			return PushNotificationBatchItem{Notification: n, DeviceIDs: item.DeviceIDs}
		}
		a, b, c := event("a"), event("b"), event("c")
		page := []PushNotificationBatchItem{a, b}
		reversed := b
		reversed.DeviceIDs = []string{"device-1", "device-0"}
		enqueueTogether(page, page, []PushNotificationBatchItem{reversed, a},
			[]PushNotificationBatchItem{c, b}, []PushNotificationBatchItem{reversed, c})
		checkCounts(1 + 3*(round+1))
		at, key, err := store.EnsurePushWatermark(ctx, now)
		if err != nil || !at.Equal(now) || key != c.Notification.SourceEventKey {
			t.Fatalf("cursor after overlapping batches = %v %q, err %v", at, key, err)
		}
	}

	// Reusing the same event ID for a different source is a real conflict.
	// It must roll back the cursor and keep driver details private.
	conflict := item.Notification
	conflict.SourceEventKey = "another-source"
	err = store.EnqueuePushNotifications(ctx, []PushNotificationBatchItem{{Notification: conflict}}, now.Add(time.Minute), conflict.SourceEventKey)
	if err == nil || err.Error() != "push delivery store operation failed" {
		t.Fatalf("expected a redacted conflict error, got %v", err)
	}
	if at, _, err := store.EnsurePushWatermark(ctx, now); err != nil || !at.Equal(now) {
		t.Fatalf("failed batch moved cursor to %v, err %v", at, err)
	}
}

// completeAsBeforeMigration0452 is CompletePushDelivery's statement in the
// bex-api that can still run beside this one during a rolling update.
const completeAsBeforeMigration0452 = `
	UPDATE push_deliveries
	SET delivered_at = $6, last_attempted_at = $6, attempt_count = attempt_count + 1,
	    claimed_until = NULL
	WHERE tenant_id = $1 AND subject = $2 AND device_id = $3
	  AND source_event_key = $4 AND claimed_until = $5
	  AND accepted_at IS NULL AND failed_at IS NULL AND delivered_at IS NULL`

func TestPGStoreCompletedPushDeliveryIsNeverClaimedAgain(t *testing.T) {
	st, pool := byIDRoutingStore(t)
	ctx := context.Background()
	stamp := fmt.Sprintf("%d", time.Now().UnixNano())
	subject := "push-complete-" + stamp
	tenant, err := st.CreateWorkspace(ctx, "push-complete-"+stamp, PlanHobby, subject)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })
	if _, err := st.UpsertWebPushSubscription(ctx, WebPushSubscription{
		TenantID: tenant.ID, Subject: subject, BrowserID: "wp-browser",
		Endpoint: "https://push.example.com/complete-" + stamp, P256dh: "BNpg", Auth: "authsecret16bytes",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertDevicePushSubscription(ctx, DevicePushSubscription{
		TenantID: tenant.ID, Subject: subject, DeviceID: "phone", SessionID: "session",
		Provider: "expo", Platform: "ios", Token: "ExponentPushToken[complete-" + stamp + "]",
	}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	enqueue := func(t *testing.T, source string) {
		t.Helper()
		n := validPushNotificationForTest(tenant.ID, subject, ids.New(ids.Service), now)
		n.SourceEventKey = source
		n.EventID = ids.Derive(ids.Event, tenant.ID, subject, source)
		if err := st.EnqueuePushNotifications(ctx, []PushNotificationBatchItem{
			{Notification: n, DeviceIDs: []string{"wp-browser", "phone"}},
		}, now, source); err != nil {
			t.Fatal(err)
		}
	}
	claim := func(t *testing.T, at time.Time) []DuePushDelivery {
		t.Helper()
		due, err := st.ClaimDuePushDeliveries(ctx, at, at.Add(time.Minute), 10)
		if err != nil {
			t.Fatal(err)
		}
		return due
	}
	wantClosed := func(t *testing.T) {
		t.Helper()
		later := now.Add(24 * time.Hour)
		if due := claim(t, later); len(due) != 0 {
			t.Errorf("claimed %d completed deliveries again", len(due))
		}
		if due, err := st.ClaimDuePushReceipts(ctx, later, later.Add(time.Minute), 10); err != nil || len(due) != 0 {
			t.Errorf("receipt claims = %d, %v, want none", len(due), err)
		}
	}

	t.Run("completed by this version", func(t *testing.T) {
		// Without the trigger, which would hide a completion that forgets
		// accepted_at.
		if _, err := pool.Exec(ctx, `ALTER TABLE push_deliveries DISABLE TRIGGER push_deliveries_close_delivered`); err != nil {
			t.Fatal(err)
		}
		defer func() {
			if _, err := pool.Exec(ctx, `ALTER TABLE push_deliveries ENABLE TRIGGER push_deliveries_close_delivered`); err != nil {
				t.Error(err)
			}
		}()
		before, err := st.PushDeliveryStats(ctx)
		if err != nil {
			t.Fatal(err)
		}
		enqueue(t, "this-version")
		due := claim(t, now)
		if len(due) != 2 {
			t.Fatalf("claimed %d deliveries, want 2", len(due))
		}
		for _, d := range due {
			if done, err := st.CompletePushDelivery(ctx, d, now); err != nil || !done {
				t.Fatalf("complete %s = %v, %v", d.DeviceID, done, err)
			}
		}
		wantClosed(t)
		after, err := st.PushDeliveryStats(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if after.Pending != before.Pending || after.Terminal != before.Terminal+2 {
			t.Errorf("stats went from %+v to %+v, want two more terminal rows only", before, after)
		}
	})

	t.Run("completed by an older version beside this one", func(t *testing.T) {
		enqueue(t, "older-version")
		due := claim(t, now)
		if len(due) != 2 {
			t.Fatalf("claimed %d deliveries, want 2", len(due))
		}
		for _, d := range due {
			if _, err := pool.Exec(ctx, completeAsBeforeMigration0452,
				d.TenantID, d.Subject, d.DeviceID, d.SourceEventKey, d.ClaimedUntil, now); err != nil {
				t.Fatal(err)
			}
		}
		wantClosed(t)
	})

	t.Run("completed before the migration", func(t *testing.T) {
		// 0452 on a stand-in for the table, holding what a bex-api from
		// before it left: a delivered row it never accepted, one a receipt
		// accepted first, and one still pending.
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if _, err := tx.Exec(ctx, `
			CREATE SCHEMA migration_0452_push_closed;
			SET LOCAL search_path TO migration_0452_push_closed;
			CREATE TABLE push_deliveries (device_id text PRIMARY KEY, accepted_at timestamptz, delivered_at timestamptz);
			INSERT INTO push_deliveries VALUES
				('web', NULL, '2026-12-20T10:00:00Z'),
				('phone', '2026-12-20T09:59:00Z', '2026-12-20T10:00:00Z'),
				('pending', NULL, NULL);
		`); err != nil {
			t.Fatal(err)
		}
		sql, err := migrationsFS.ReadFile("migrations/0452_push_delivery_closed.up.sql")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, string(sql)); err != nil {
			t.Fatalf("0452: %v", err)
		}
		delivered := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
		receipt := delivered.Add(-time.Minute)
		for device, want := range map[string]*time.Time{"web": &delivered, "phone": &receipt, "pending": nil} {
			var got *time.Time
			if err := tx.QueryRow(ctx, `SELECT accepted_at FROM push_deliveries WHERE device_id = $1`, device).Scan(&got); err != nil {
				t.Fatal(err)
			}
			if (got == nil) != (want == nil) || got != nil && !got.Equal(*want) {
				t.Errorf("%s accepted_at = %v after the migration, want %v", device, got, want)
			}
		}
	})

	t.Run("a sent phone delivery still waits for its receipt", func(t *testing.T) {
		enqueue(t, "phone-receipt")
		for _, d := range claim(t, now) {
			if d.DeviceID != "phone" {
				continue
			}
			if ok, err := st.AcceptPushDelivery(ctx, d, "ticket", now, now.Add(15*time.Minute)); err != nil || !ok {
				t.Fatalf("accept = %v, %v", ok, err)
			}
		}
		at := now.Add(15 * time.Minute)
		due, err := st.ClaimDuePushReceipts(ctx, at, at.Add(time.Minute), 10)
		if err != nil || len(due) != 1 {
			t.Fatalf("receipt claims = %d, %v, want 1", len(due), err)
		}
		if ok, err := st.RecordPushReceipt(ctx, due[0], "", at, at, true, false, false); err != nil || !ok {
			t.Fatalf("receipt = %v, %v", ok, err)
		}
		var acceptedAt time.Time
		if err := pool.QueryRow(ctx, `SELECT accepted_at FROM push_deliveries
			WHERE tenant_id = $1 AND device_id = 'phone' AND source_event_key = 'phone-receipt'`, tenant.ID).Scan(&acceptedAt); err != nil {
			t.Fatal(err)
		}
		if !acceptedAt.Equal(now) {
			t.Errorf("accepted_at = %v after the receipt, want the send's %v", acceptedAt, now)
		}
	})
}

// TestPGStoreAlertKeepsItsTextAndEachReadersLanguage: what an alert needs to be
// written in another language survives the queue, and a delivery is claimed with
// the language its phone or browser registered with last (w42-routine/077).
func TestPGStoreAlertKeepsItsTextAndEachReadersLanguage(t *testing.T) {
	st, pool := byIDRoutingStore(t)
	ctx := context.Background()
	stamp := fmt.Sprintf("%d", time.Now().UnixNano())
	subject := "push-language-" + stamp
	tenant, err := st.CreateWorkspace(ctx, "push-language-"+stamp, PlanHobby, subject)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })
	register := func(phone, browser string) {
		t.Helper()
		if _, err := st.UpsertDevicePushSubscription(ctx, DevicePushSubscription{
			TenantID: tenant.ID, Subject: subject, DeviceID: "phone", SessionID: "session", Provider: "expo",
			Platform: "ios", Token: "ExponentPushToken[language-" + stamp + "]", Language: phone,
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := st.UpsertWebPushSubscription(ctx, WebPushSubscription{
			TenantID: tenant.ID, Subject: subject, BrowserID: "wp-browser", Endpoint: "https://push.example.com/language-" + stamp,
			P256dh: "BNpg", Auth: "authsecret16bytes", Language: browser,
		}); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	n := validPushNotificationForTest(tenant.ID, subject, ids.New(ids.Service), now)
	n.EventType = "server_failed"
	n.Text = AlertText{Key: "server_failed_exit", Name: `a "quoted" 名前`, Detail: "137"}

	register("ja", "de")
	if err := st.EnqueuePushNotifications(ctx, []PushNotificationBatchItem{
		{Notification: n, DeviceIDs: []string{"phone", "wp-browser"}},
	}, now, n.SourceEventKey); err != nil {
		t.Fatal(err)
	}
	claimedIn := func(at time.Time) map[string]string {
		t.Helper()
		due, err := st.ClaimDuePushDeliveries(ctx, at, at.Add(time.Minute), 10)
		if err != nil {
			t.Fatal(err)
		}
		languages := map[string]string{}
		for _, d := range due {
			if d.TenantID != tenant.ID {
				continue
			}
			languages[d.DeviceID] = d.Language
			if d.Text != n.Text || d.Title != n.Title || d.Body != n.Body {
				t.Errorf("%s claimed %+v %q %q, want %+v beside the English words", d.DeviceID, d.Text, d.Title, d.Body, n.Text)
			}
		}
		return languages
	}
	if got, want := claimedIn(now), map[string]string{"phone": "ja", "wp-browser": "de"}; !maps.Equal(got, want) {
		t.Errorf("claimed languages = %v, want %v", got, want)
	}
	// The next registration names another language, or none, as an older app does.
	register("", "pt-BR")
	if got, want := claimedIn(now.Add(time.Hour)), map[string]string{"phone": "", "wp-browser": "pt-BR"}; !maps.Equal(got, want) {
		t.Errorf("languages after registering again = %v, want %v", got, want)
	}

	// A bex-api from before migration 0468 names no text.
	if _, err := pool.Exec(ctx, `
		INSERT INTO push_notifications (tenant_id, subject, source_event_key, event_id, event_type, title, body,
			urgency, resource_kind, resource_id, deep_link, occurred_at, deliver_at)
		VALUES ($1, $2, 'older', $3, 'deploy_failed', 'Deploy failed', 'api deploy failed.', 'important', 'service', $4, $5, $6, $6)`,
		tenant.ID, subject, ids.New(ids.Event), n.ResourceID, n.DeepLink, now.Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	inbox, err := st.ListOwnPushNotifications(ctx, tenant.ID, subject, 10, nil)
	if err != nil || len(inbox) != 2 {
		t.Fatalf("inbox = %+v, %v, want two rows", inbox, err)
	}
	if inbox[0].Text != n.Text || inbox[1].Text != (AlertText{}) || inbox[1].Body != "api deploy failed." {
		t.Errorf("inbox texts = %+v and %+v, want %+v and none", inbox[0].Text, inbox[1].Text, n.Text)
	}
}
