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
	"strings"
	"testing"
	"time"
)

// Every bounded diagnostic is stored even when a character lies across its cap:
// Postgres refuses half a character (SQLSTATE 22021), which lost the write the
// diagnostic came with (w34-routine/250).
func TestPGBoundedDiagnosticsKeepWholeCharacters(t *testing.T) {
	s, ctx := newBillingTestStore(t)
	tenant, err := s.CreateTenant(ctx, "bounded-diagnostics", "hobby")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Hour)
	// straddling is limit-1 ASCII bytes and a two-byte character across the cap.
	straddling := func(limit int) string { return strings.Repeat("x", limit-1) + "\u00e9 tail" }
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := s.Pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	stored := func(what string, limit int, sql string, args ...any) {
		t.Helper()
		var got string
		if err := s.Pool.QueryRow(ctx, sql, args...).Scan(&got); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if want := strings.Repeat("x", limit-1); got != want {
			t.Errorf("%s stored %d bytes, want the %d before the split character", what, len(got), len(want))
		}
	}

	exec(`INSERT INTO account_deletions (subject, deleted_marker) VALUES ('bounded', 'deleted:bounded')`)
	if err := s.FailAccountDeletion(ctx, "bounded", straddling(500)); err != nil {
		t.Errorf("FailAccountDeletion: %v", err)
	}
	stored("account deletion", 500, `SELECT last_error FROM account_deletions WHERE subject='bounded'`)

	exec(`INSERT INTO tenant_members (tenant_id, subject, role) VALUES ($1, 'bounded', 'admin')`, tenant.ID)
	exec(`INSERT INTO membership_role_reconciliations (tenant_id, subject, role) VALUES ($1, 'bounded', 'admin')`, tenant.ID)
	if err := s.FailRoleReconciliation(ctx, tenant.ID, "bounded", "admin", straddling(2000)); err != nil {
		t.Errorf("FailRoleReconciliation: %v", err)
	}
	stored("role reconciliation", 2000, `SELECT COALESCE(last_error, '') FROM membership_role_reconciliations WHERE tenant_id=$1 AND subject='bounded'`, tenant.ID)

	exec(`INSERT INTO billing_lifecycles (workspace_id, status, transition_version) VALUES ($1, $2, 1)
		ON CONFLICT (workspace_id) DO UPDATE SET status=EXCLUDED.status, transition_version=1`, tenant.ID, BillingEnforcing)
	if err := s.FailBillingLifecycleWork(ctx, tenant.ID, 1, straddling(300), now, now); err != nil {
		t.Errorf("FailBillingLifecycleWork: %v", err)
	}
	stored("billing lifecycle", 300, `SELECT last_error FROM billing_lifecycles WHERE workspace_id=$1`, tenant.ID)

	exec(`INSERT INTO billing_notifications (workspace_id, transition_version, status, next_attempt_at) VALUES ($1, 1, $2, $3)`, tenant.ID, BillingGrace, now)
	if err := s.FailBillingNotification(ctx, tenant.ID, 1, straddling(300), now); err != nil {
		t.Errorf("FailBillingNotification: %v", err)
	}
	stored("billing notification", 300, `SELECT last_error FROM billing_notifications WHERE workspace_id=$1`, tenant.ID)

	row := HourlyRow{WorkspaceID: tenant.ID, ServiceID: "srv-bounded", Kind: UsageKindEgressBytes, ResourceKind: ResourceKindService, WindowStart: now.Add(-72 * time.Hour), Quantity: 1024}
	if err := s.UpsertUsageHourly(ctx, row); err != nil {
		t.Fatal(err)
	}
	attempt := UsageExportAttempt{Row: row, TransactionID: "tx-bounded", EventName: "egress_gib"}
	if err := s.MarkUsageAttempted(ctx, []UsageExportAttempt{attempt}, now); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordUsageExportResult(ctx, nil, []UsageExportReject{{Attempt: attempt, Code: straddling(80), Message: straddling(240)}}, now); err != nil {
		t.Fatalf("RecordUsageExportResult: %v", err)
	}
	stored("export reject code", 80, `SELECT error_code FROM billing_export_issues WHERE transaction_id='tx-bounded'`)
	stored("export reject message", 240, `SELECT error_message FROM billing_export_issues WHERE transaction_id='tx-bounded'`)
	if _, err := s.ResolveBillingExportIssue(ctx, attempt.TransactionID, "retry", "ops", straddling(240), now); err != nil {
		t.Fatalf("ResolveBillingExportIssue: %v", err)
	}
	stored("export resolution reason", 240, `SELECT reason FROM billing_export_issues WHERE transaction_id='tx-bounded'`)
}
