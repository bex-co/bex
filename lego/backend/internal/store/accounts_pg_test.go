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
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

func TestAccountDeletionStorePG(t *testing.T) {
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
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, `TRUNCATE account_deletions, cli_telemetry_events, oauth_revocations, owner_ids, tenants CASCADE`); err != nil {
		t.Fatal(err)
	}
	// A pending deletion refuses its subject a workspace, and the tests after
	// this one in its database create theirs for the same subjects.
	defer func() {
		if _, err := pool.Exec(ctx, `TRUNCATE account_deletions CASCADE`); err != nil {
			t.Error(err)
		}
	}()
	st := NewPGStore(pool)

	solo, err := st.CreateWorkspace(ctx, "solo", PlanHobby, "identity-a")
	if err != nil {
		t.Fatal(err)
	}
	shared, err := st.CreateWorkspace(ctx, "shared", PlanPro, "identity-a")
	if err != nil {
		t.Fatal(err)
	}
	blocked, err := st.CreateWorkspace(ctx, "blocked", PlanPro, "identity-a")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO tenant_members (tenant_id, subject, role) VALUES
		($1, 'identity-b', 'admin'), ($2, 'identity-b', 'viewer'), ($3, 'key-a', 'developer')`, shared.ID, blocked.ID, solo.ID); err != nil {
		t.Fatal(err)
	}

	machineSubjects := []string{"key-a"}
	preview, err := st.PreviewAccountDeletion(ctx, "identity-a", machineSubjects)
	if err != nil {
		t.Fatal(err)
	}
	actions := map[string]string{}
	for _, row := range preview {
		actions[row.ID] = row.Action
	}
	if actions[solo.ID] != "delete" || actions[shared.ID] != "leave" || actions[blocked.ID] != "blocked" {
		t.Fatalf("disposition=%v", actions)
	}
	if _, err := st.BeginAccountDeletion(ctx, "identity-a", "a@example.com", machineSubjects); err == nil {
		t.Fatal("blocked deletion wrote an intent")
	} else {
		var blockedErr *AccountDeletionBlockedError
		if !errors.As(err, &blockedErr) || len(blockedErr.Workspaces) != 1 {
			t.Fatalf("blocked error=%v", err)
		}
	}
	pending, err := st.AccountDeletionTombstoned(ctx, "identity-a")
	if err != nil || pending {
		t.Fatalf("pending after blocker=%v err=%v", pending, err)
	}

	if _, err := pool.Exec(ctx, `UPDATE tenant_members SET role = 'admin' WHERE tenant_id = $1 AND subject = 'identity-b'`, blocked.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO oauth_revocations (subject, client_id) VALUES ('identity-a', 'agent-client')`); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordSandboxLifecycleEvent(ctx, SandboxLifecycleEvent{
		ID: "event-before-deletion", WorkspaceID: shared.ID, SandboxID: "sandbox-before-deletion",
		LifecycleType: "RESUMING", ActorSubject: "identity-a", APIKeyID: "key-a", At: time.Now(),
	}); err != nil {
		t.Fatalf("seed lifecycle attribution: %v", err)
	}
	deletion, err := st.BeginAccountDeletion(ctx, "identity-a", "a@example.com", machineSubjects)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	if deletion.DeletedMarker == "" || deletion.State != AccountDeletionPending {
		t.Fatalf("deletion=%+v", deletion)
	}
	if _, err := st.CreateSSHKey(ctx, SSHKey{
		ID: "ssk-deletion-pending", Subject: "identity-a", Name: "too-late",
		PublicKey: "ssh-ed25519 AAAATEST", Fingerprint: "SHA256:deletion-pending",
	}); !errors.Is(err, ErrAccountDeletionPending) {
		t.Fatalf("SSH key creation after tombstone = %v, want ErrAccountDeletionPending", err)
	}
	var lateKeys int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM ssh_keys WHERE subject = 'identity-a'`).Scan(&lateKeys); err != nil {
		t.Fatal(err)
	}
	if lateKeys != 0 {
		t.Fatalf("SSH key survived deletion gate: %d", lateKeys)
	}
	claimed, err := st.ClaimAccountDeletions(ctx, 10)
	if err != nil || len(claimed) != 1 || claimed[0].DeletedMarker != deletion.DeletedMarker {
		t.Fatalf("claim=%+v err=%v", claimed, err)
	}
	if err := st.AdvanceAccountDeletion(ctx, "identity-a", AccountDeletionPending, AccountDeletionCleaning); err != nil {
		t.Fatalf("advance: %v", err)
	}
	var leaseRetained bool
	if err := pool.QueryRow(ctx, `SELECT claimed_until > now() FROM account_deletions WHERE subject = 'identity-a'`).Scan(&leaseRetained); err != nil {
		t.Fatal(err)
	}
	if !leaseRetained {
		t.Fatal("intermediate transition released its worker lease")
	}
	if err := st.RemoveAccountMember(ctx, shared.ID, "identity-a"); err != nil {
		t.Fatalf("leave shared: %v", err)
	}
	if err := st.InsertCLITelemetryEvent(ctx, CLITelemetryEvent{
		ID: "cte-deletion-probe", Subject: "identity-a", WorkspaceID: shared.ID,
		Command: "services list", InstallationID: "install-probe",
	}); err != nil {
		t.Fatalf("seed telemetry: %v", err)
	}
	if err := st.CleanupAccountSubject(ctx, "identity-a", deletion.DeletedMarker); err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	var telemetryRows int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM cli_telemetry_events WHERE subject = 'identity-a'`).Scan(&telemetryRows); err != nil {
		t.Fatal(err)
	}
	if telemetryRows != 0 {
		t.Fatalf("telemetry rows survived account deletion: %d", telemetryRows)
	}
	if err := st.CleanupAccountSubject(ctx, "identity-a", deletion.DeletedMarker); err != nil {
		t.Fatalf("idempotent cleanup: %v", err)
	}
	var markerRows int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM owner_ids WHERE subject = $1`, deletion.DeletedMarker).Scan(&markerRows); err != nil {
		t.Fatal(err)
	}
	if markerRows != 1 {
		t.Fatalf("deleted marker rows=%d", markerRows)
	}
	var revocationSubject string
	if err := pool.QueryRow(ctx, `SELECT subject FROM oauth_revocations WHERE client_id = 'agent-client'`).Scan(&revocationSubject); err != nil {
		t.Fatal(err)
	}
	if revocationSubject != deletion.DeletedMarker {
		t.Fatalf("OAuth revocation subject=%q want deleted marker", revocationSubject)
	}
	events, err := st.SandboxLatestLifecycleEvents(ctx, shared.ID, "sandbox-before-deletion")
	if err != nil || len(events) != 1 || events[0].ActorSubject != "" || events[0].APIKeyID != "" {
		t.Fatalf("lifecycle events = %+v, %v, want one anonymized event", events, err)
	}

	if err := st.FailAccountDeletion(ctx, "identity-a", strings.Repeat("x", 700)); err != nil {
		t.Fatalf("record retry: %v", err)
	}
	var errorLength int
	var claimReleased, backedOff bool
	if err := pool.QueryRow(ctx, `
		SELECT length(last_error), claimed_until IS NULL, next_attempt_at > now()
		FROM account_deletions WHERE subject = 'identity-a'`,
	).Scan(&errorLength, &claimReleased, &backedOff); err != nil {
		t.Fatal(err)
	}
	if errorLength != 500 || !claimReleased || !backedOff {
		t.Fatalf("retry metadata length=%d released=%v backedOff=%v", errorLength, claimReleased, backedOff)
	}
	if _, err := pool.Exec(ctx, `UPDATE account_deletions SET next_attempt_at = now() - interval '1 second' WHERE subject = 'identity-a'`); err != nil {
		t.Fatal(err)
	}
	reclaimed, err := st.ClaimAccountDeletions(ctx, 1)
	if err != nil || len(reclaimed) != 1 || reclaimed[0].Subject != "identity-a" {
		t.Fatalf("reclaim=%+v err=%v", reclaimed, err)
	}

	concurrent, err := st.CreateWorkspace(ctx, "concurrent-begin", PlanHobby, "identity-concurrent")
	if err != nil {
		t.Fatal(err)
	}
	const beginWorkers = 8
	beginResults := make(chan AccountDeletion, beginWorkers)
	beginErrors := make(chan error, beginWorkers)
	var beginWG sync.WaitGroup
	for range beginWorkers {
		beginWG.Add(1)
		go func() {
			deletion, beginErr := st.BeginAccountDeletion(ctx, "identity-concurrent", "concurrent@example.com", []string{})
			if beginErr != nil {
				beginErrors <- beginErr
				beginWG.Done()
				return
			}
			beginResults <- deletion
			beginWG.Done()
		}()
	}
	beginWG.Wait()
	close(beginResults)
	close(beginErrors)
	for beginErr := range beginErrors {
		t.Fatalf("concurrent begin: %v", beginErr)
	}
	markers := map[string]bool{}
	for result := range beginResults {
		markers[result.DeletedMarker] = true
	}
	if len(markers) != 1 {
		t.Fatalf("concurrent begin markers=%v", markers)
	}
	var intentRows int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM account_deletions WHERE subject = 'identity-concurrent'`).Scan(&intentRows); err != nil {
		t.Fatal(err)
	}
	if intentRows != 1 {
		t.Fatalf("concurrent begin wrote %d rows", intentRows)
	}
	if len(concurrent.ID) == 0 {
		t.Fatal("concurrent workspace missing")
	}

	raceWorkspace, err := st.CreateWorkspace(ctx, "last-admin-race", PlanPro, "identity-race-a")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO tenant_members (tenant_id, subject, role) VALUES ($1, 'identity-race-b', 'admin')`, raceWorkspace.ID); err != nil {
		t.Fatal(err)
	}
	removeErrors := make(chan error, 2)
	var removeWG sync.WaitGroup
	for _, subject := range []string{"identity-race-a", "identity-race-b"} {
		subject := subject
		removeWG.Add(1)
		go func() {
			removeErrors <- st.RemoveAccountMember(ctx, raceWorkspace.ID, subject)
			removeWG.Done()
		}()
	}
	removeWG.Wait()
	close(removeErrors)
	var removed, refused int
	for removeErr := range removeErrors {
		switch {
		case removeErr == nil:
			removed++
		case errors.Is(removeErr, ErrLastAdmin):
			refused++
		default:
			t.Fatalf("last-admin race: %v", removeErr)
		}
	}
	var remainingAdmins int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM tenant_members WHERE tenant_id = $1 AND role = 'admin'`, raceWorkspace.ID).Scan(&remainingAdmins); err != nil {
		t.Fatal(err)
	}
	if removed != 1 || refused != 1 || remainingAdmins != 1 {
		t.Fatalf("last-admin race removed=%d refused=%d admins=%d", removed, refused, remainingAdmins)
	}
}

// accountDeletionDispositions implements ADR086's coverage contract. The ADR
// states policy; these entries name the actual cleanup or deliberate retention.
// Naming a column differently must not let personal data evade this inventory.
var accountDeletionDispositions = map[string]string{
	"account_deletions.subject":                    "retain: permanent fail-closed tombstone prevents onboarding the deleted subject",
	"audit_events.caller":                          "anonymize: CleanupAccountSubject replaces caller with the deleted marker",
	"audit_events.caller_method":                   "retain: authentication method category, not a personal identifier; audit retention applies",
	"audit_events.oauth_client_id":                 "retain: OAuth application provenance shared across users; audit retention applies",
	"billing_export_issues.actor":                  "retain: operator-supplied financial repair label from the internal control-plane API, not a customer identity binding",
	"egress_attack_windows.actor":                  "retain: the bex operator who declared a DDoS attack window over the internal control-plane API, a billing record and not a customer identity binding (w4/m709)",
	"egress_attack_windows.withdrawn_by":           "retain: the bex operator who withdrew a DDoS attack window over the internal control-plane API (w4/m709)",
	"egress_attack_window_changes.actor":           "retain: the bex operator behind each declaration, extension and withdrawal of a DDoS attack window, the operator audit trail (w4/m709)",
	"cli_telemetry_events.subject":                 "delete: CleanupAccountSubject removes linkable installation diagnostics",
	"deploys.triggered_by":                         "anonymize: CleanupAccountSubject replaces deploy trigger provenance on surviving workspace resources",
	"deploys.canceled_by":                          "anonymize: CleanupAccountSubject replaces who canceled a deploy on surviving workspace resources (w1/m762)",
	"cron_run_actors.triggered_by":                 "anonymize: CleanupAccountSubject replaces who triggered a cron run on surviving workspace resources (w4/631)",
	"cron_run_actors.canceled_by":                  "anonymize: CleanupAccountSubject replaces who canceled a cron run on surviving workspace resources (w4/631)",
	"device_push_subscriptions.subject":            "cascade: membership deletion removes personal push endpoints",
	"github_claim_selections.subject":              "delete: CleanupAccountSubject removes pending authorization choices",
	"github_connect_transactions.subject":          "delete: CleanupAccountSubject removes transient authorization state",
	"slack_connect_transactions.subject":           "delete: CleanupAccountSubject removes transient authorization state",
	"notification_slack_connections.created_by":    "anonymize: CleanupAccountSubject replaces who connected the workspace's Slack destination, which outlives the member (w6/m1034)",
	"log_subscription_slots.subject":               "delete: CleanupAccountSubject removes active log-subscription leases (which also expire within 60s, w8/m579)",
	"membership_role_reconciliations.subject":      "cascade: membership deletion removes pending role reconciliation",
	"notification_settings.subject":                "delete: CleanupAccountSubject removes personal preferences",
	"oauth_revocations.client_id":                  "retain: client identifier preserves revoked machine credentials and OAuth application correlation; never a bearer secret",
	"organization_api_keys.client_id":              "retain: an org audit-log key's Hydra client id, a credential identifier and not a person; the row is the key's tombstone (ADR115 D11)",
	"organization_api_keys.created_by":             "anonymize: CleanupAccountSubject replaces the creator and revokes the key's row; account credential cleanup deletes its Hydra client with every key the person made (w1/m657)",
	"oauth_revocations.subject":                    "anonymize: CleanupAccountSubject replaces human subject; machine revocation tombstones remain terminal",
	"owner_ids.subject":                            "anonymize: CleanupAccountSubject replaces subject while retaining the public owner mapping",
	"product_activity_events.actor_id":             "anonymize: CleanupAccountSubject clears the identifier",
	"product_activity_events.actor_type":           "anonymize: CleanupAccountSubject sets the deleted actor's type to unknown",
	"push_deliveries.subject":                      "cascade: membership deletion removes notifications and their deliveries",
	"user_theme_settings.subject":                  "delete: CleanupAccountSubject removes the account's Dashboard and Log Explorer themes (w3/m531)",
	"mcp_session_workspaces.subject":               "delete: CleanupAccountSubject removes the workspaces the account selected in its MCP sessions, which expire within 24 hours anyway (w37/m946)",
	"avatar_uploads.subject":                       "delete: CleanupAccountSubject removes the account's open avatar upload slots, which expire within 10 minutes anyway; its avatar (keyed by own- id) goes with them (w1/m648)",
	"avatar_uploads.oauth_client_id":               "delete: the app whose token asked for the slot goes with the slot, as avatar_uploads.subject",
	"agent_session_attachments.created_by":         "anonymize: CleanupAccountSubject replaces the uploader; an unbound upload then has no owner and expires within 24 hours",
	"agent_skills.updated_by":                      "anonymize: CleanupAccountSubject replaces the last editor on surviving workspace skills (ADR099)",
	"agent_skill_versions.created_by":              "anonymize: CleanupAccountSubject replaces the saver on surviving skill versions (ADR099)",
	"agent_automations.notify_email":               "retain: which run outcomes email the creator (always/on_failure/on_success/never), a setting, not an address; the recipient is resolved from created_by at send time (w9/m343)",
	"agent_session_feedback.actor":                 "anonymize: CleanupAccountSubject replaces the member a PR comment steers as; a pending item then steers as the marker, which is refused, and is dropped (ADR047 D11)",
	"agent_automations.app_subject":                "anonymize: CleanupAccountSubject replaces the member whose connected app set the automation up, with the marker oauth_revocations.subject takes (ADR101 D4)",
	"agent_automations.app_client_id":              "retain: OAuth application provenance shared across users, compared with oauth_revocations before each run; never a bearer secret",
	"agent_automations.created_by":                 "anonymize: CleanupAccountSubject replaces the creator; the marker is no member, so the scheduler pauses the automation as creator_lost_access (ADR101)",
	"agent_sessions.created_by":                    "anonymize: CleanupAccountSubject replaces the creator; the marker is no member, so the session can no longer spawn children (ADR102 D9)",
	"agent_sessions.editor_opened_by":              "anonymize: CleanupAccountSubject clears the member the editor's sandbox was opened for, which then gets no Git credential of its own (ADR054 D8)",
	"agent_session_turns.started_by":               "anonymize: CleanupAccountSubject replaces the member the turn worked for (ADR047 D12)",
	"alert_email_events.member_subject":            "cascade: subject again, null for the workspace's own email (w39/m6)",
	"alert_email_streams.member_subject":           "cascade: subject again, null for the workspace's own email (w39/m6)",
	"alert_email_events.subject":                   "cascade: membership deletion removes failure-alert dedupe records",
	"alert_email_streams.subject":                  "cascade: membership deletion removes failure-alert state",
	"push_notifications.subject":                   "cascade: membership deletion removes personal notification state",
	"registry_credentials.created_by":              "anonymize: CleanupAccountSubject replaces creator on surviving workspace resources",
	"ssh_keys.subject":                             "delete: account credential cleanup removes SSH access before identity deletion",
	"object_multipart_uploads.created_by":          "retain: the access key id (s3k-) that started an unfinished upload, a credential id and not a person; the upload is aborted with its workspace or after 7 days without a part, and the key itself is disposed of with its creator (ADR112 D3)",
	"object_access_keys.created_by":                "delete: account credential cleanup deletes every S3 access key the subject made, with its OpenBao secret (objectstorage.AccessKeys.Dispose through the accounts MachineCredentials), and CleanupAccountSubject deletes any row left (ADR112 D3)",
	"sandbox_executions.subject":                   "anonymize: CleanupAccountSubject replaces the caller in sandbox execution history (w32/m298)",
	"sandbox_snapshots.requested_by":               "anonymize: CleanupAccountSubject replaces who asked for a snapshot capture, which only its per-user rate limit reads (w32/m285)",
	"sandbox_group_credential_versions.updated_by": "anonymize: CleanupAccountSubject replaces the editor on surviving sandbox group credential versions (w2/m532)",
	"ssh_sessions.subject":                         "anonymize: CleanupAccountSubject replaces subject in operational history",
	"tenant_invites.email":                         "anonymize: cleanupAccountEmail deletes pending invitations and anonymizes accepted history",
	"tenant_invites.invited_by":                    "anonymize: CleanupAccountSubject replaces inviter provenance",
	"tenant_members.subject":                       "delete: account workspace disposition removes memberships and dependent state",
	"tenant_members.created_by":                    "delete: account credential cleanup revokes every API key the subject created (apikeys.AccountTeardown unbinds each), deleting the machine rows that name them (w9/m481)",
	"organization_members.subject":                 "delete: CleanupAccountSubject removes the account from every organization (w7/m464)",
	"organization_invites.email":                   "anonymize: cleanupAccountEmail deletes pending org invitations and anonymizes accepted history",
	"organization_invites.invited_by":              "anonymize: CleanupAccountSubject replaces inviter provenance",
	"tenants.email":                                "delete: cleanupAccountEmail clears matching account addresses, so the workspace's email is its owner's again; other shared mailboxes remain (w39/m6)",
	"tenants.billing_email":                        "anonymize: cleanupAccountEmail replaces matching account addresses, which then read as none (LiveEmail); alternate workspace-owned financial contacts remain",
	"sandbox_lifecycle_events.user_email":          "anonymize: cleanupAccountEmail replaces the person a sandbox's created event names, and CleanupAccountSubject clears an older address of theirs (w1/m658)",
	"sandbox_lifecycle_events.actor_subject":       "anonymize: CleanupAccountSubject clears the lifecycle actor and their API key identifier",
	"tenants.owner_identity_id":                    "anonymize: RemoveAccountMember clears the owner binding on surviving workspaces; other workspaces are deleted",
	"webhook_delivery_attempts.requested_by":       "anonymize: CleanupAccountSubject replaces manual replay provenance; trigger permits only the recorded deleted marker with all other evidence unchanged",
	"webhook_endpoints.created_by":                 "anonymize: CleanupAccountSubject replaces creator on surviving workspace resources",
	"webpush_subscriptions.subject":                "cascade: membership deletion removes personal push endpoints",
	"workspace_creation_attempts.billing_email":    "anonymize: matching addresses at intent, all owned attempt addresses during subject cleanup; retain provider correlations for cleanup",
	"workspace_creation_attempts.owner_subject":    "anonymize: CleanupAccountSubject replaces owner; terminal attempt retention remains 30 days",
}

func accountDeletionInventory(ctx context.Context, db schemaQuerier) error {
	columns, err := schemaColumns(ctx, db, "c.column_name ~ $1", `(^|_)(subject|email|identity_id|user_id|client_id)$|_by$|^(caller.*|actor.*)$`)
	if err != nil {
		return err
	}
	return checkSchemaDispositions(columns, accountDeletionDispositions)
}

func TestAccountDeletionInventoryPG(t *testing.T) {
	st := newReplayTestStore(t)
	if err := accountDeletionInventory(context.Background(), st.Pool); err != nil {
		t.Fatal(err)
	}
	t.Logf("identity/provenance inventory: %d declared columns", len(accountDeletionDispositions))
}

func TestAccountDeletionInventoryRejectsUndeclaredShapesPG(t *testing.T) {
	st := newReplayTestStore(t)
	ctx := context.Background()
	if err := accountDeletionInventory(ctx, st.Pool); err != nil {
		t.Fatal(err)
	}
	tx, err := st.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// Use the real migrated public schema, just like a future migration. Every
	// shape below would evade the old seven-exact-name census.
	if _, err := tx.Exec(ctx, `CREATE TABLE census_identity_violation (
		foo_subject text, bar_email text, account_identity_id text,
		actor_label text, caller_id text, user_id text, oauth_client_id text,
		created_by text, invited_by text, requested_by text
	); ALTER TABLE tenants ADD COLUMN billing_contact_email text`); err != nil {
		t.Fatal(err)
	}
	err = accountDeletionInventory(ctx, tx)
	if err == nil {
		t.Fatal("identity census accepted undeclared identity/provenance columns")
	}
	for _, column := range []string{
		"foo_subject", "bar_email", "account_identity_id", "actor_label",
		"caller_id", "user_id", "oauth_client_id", "created_by", "invited_by", "requested_by",
	} {
		if !strings.Contains(err.Error(), "census_identity_violation."+column) {
			t.Errorf("census did not report %s: %v", column, err)
		}
	}
	if !strings.Contains(err.Error(), "tenants.billing_contact_email") {
		t.Errorf("census did not report a column added to an existing table: %v", err)
	}
	t.Logf("seeded migration rejected: %v", err)
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if err := accountDeletionInventory(ctx, st.Pool); err != nil {
		t.Fatalf("inventory after fixture rollback: %v", err)
	}
}
