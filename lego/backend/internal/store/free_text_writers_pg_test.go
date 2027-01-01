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
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/agenttranscript"
	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// unstorable is text PostgreSQL refuses, and stored what its row must hold. A
// writer of JSON may hold the invalid byte as U+FFFD, which encoding/json
// puts there.
const unstorable, stored = "free\x00 te\xffxt", "free text"

// freeTextRows seeds the rows the writers act on, in one workspace that ends
// with the test.
type freeTextRows struct {
	*testing.T
	st     *PGStore
	ctx    context.Context
	tenant string
	n      int
}

// name is a fresh id-shaped string.
func (f *freeTextRows) name(prefix string) string {
	f.n++
	return fmt.Sprintf("%s-%d%04d", prefix, time.Now().UnixNano(), f.n)
}

// seed inserts one row, given as alternating column and value.
func (f *freeTextRows) seed(table string, row ...any) {
	f.Helper()
	var columns, marks []string
	var args []any
	for i := 0; i < len(row); i += 2 {
		columns, args = append(columns, row[i].(string)), append(args, row[i+1])
		marks = append(marks, fmt.Sprintf("$%d", len(args)))
	}
	if _, err := f.st.Pool.Exec(f.ctx, fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)",
		table, strings.Join(columns, ", "), strings.Join(marks, ", ")), args...); err != nil {
		f.Fatalf("seed %s: %v", table, err)
	}
}

func (f *freeTextRows) app() string {
	id := f.name("srv")
	f.seed("apps", "id", id, "tenant_id", f.tenant, "name", id, "slug", id, "image", "nginx")
	return id
}

// deploy seeds an app and one deploy of it.
func (f *freeTextRows) deploy(status string, row ...any) string {
	id, _ := f.deployOf(status, row...)
	return id
}

func (f *freeTextRows) deployOf(status string, row ...any) (id, app string) {
	id, app = f.name("dep"), f.app()
	f.seed("deploys", append([]any{"id", id, "app_id", app, "trigger", TriggerAPI, "status", status}, row...)...)
	return id, app
}

// session seeds an agent session and its first turn.
func (f *freeTextRows) session(phase string, row ...any) string {
	id := f.name("ags")
	f.seed("agent_sessions", append([]any{"id", id, "workspace_id", f.tenant, "repo", "acme/web", "branch", id, "phase", phase, "turns", 1}, row...)...)
	f.seed("agent_session_turns", "session_id", id, "turn", 1, "prompt", "p", "output_schema", []byte(`{}`))
	return id
}

func (f *freeTextRows) message() string {
	return enqueue(f.T, f.st, f.session("running"), "p", "k").ID
}

func (f *freeTextRows) blueprint() Blueprint {
	return lifecycleBlueprint(f.T, f.st, Tenant{ID: f.tenant}, f.name("bp"))
}

// admitted is a Blueprint with a sync running.
func (f *freeTextRows) admitted(run BlueprintSync) (Blueprint, BlueprintSync) {
	run.State, run.StartedAt = BlueprintSyncStateRunning, time.Now().Add(-2*BlueprintRunRecoveryBound)
	b, out, err := f.st.AdmitBlueprintSyncRun(f.ctx, f.blueprint().ID, f.tenant, run)
	if err != nil {
		f.Fatal(err)
	}
	return b, out
}

func (f *freeTextRows) intent() string {
	id, b := f.name("bai"), f.blueprint()
	f.seed("blueprint_auto_sync_intents", "id", id, "blueprint_id", b.ID, "tenant_id", f.tenant, "commit_sha", "c", "path", b.Path,
		"delivery_digest", id, "state", BlueprintAutoSyncIntentClaimed, "claim_generation", 1)
	return id
}

func (f *freeTextRows) sandboxGroup() string {
	id := f.name("sbg")
	f.seed("sandbox_groups", "id", id, "workspace_id", f.tenant, "name", id, "concurrency_limit", 1)
	return id
}

func (f *freeTextRows) sandboxBuild() string {
	id := f.name("sbb")
	f.seed("sandbox_builds", "id", id, "workspace_id", f.tenant, "sandbox_group_id", f.sandboxGroup(), "name", id,
		"source_repository", "r", "source_image", "i", "source_reference", "t", "source_digest", "d")
	return id
}

func (f *freeTextRows) repoBuild() string {
	id := f.name("reb")
	f.seed("agent_repo_environment_builds", "id", id, "workspace_id", f.tenant, "repo", f.name("acme/web"), "trigger", TriggerManual, "version", "1", "status", AgentRepoEnvironmentBuildBuilding)
	return id
}

func (f *freeTextRows) charge(invoice string) AgentModelChargeKey {
	f.n++
	key := AgentModelChargeKey{WorkspaceID: f.tenant, Month: MonthStartUTC(time.Now()), Seq: f.n}
	f.seed("agent_model_threshold_charges", "workspace_id", f.tenant, "month", key.Month, "seq", key.Seq,
		"amount_microusd", 1, "amount_cents", 1, "status", AgentModelChargePending, "invoice_id", invoice)
	return key
}

// lifecycle puts the workspace's one billing lifecycle row in status.
func (f *freeTextRows) lifecycle(status string) {
	if _, err := f.st.Pool.Exec(f.ctx, `INSERT INTO billing_lifecycles (workspace_id, status, grace_deadline, transition_version) VALUES ($1, $2, now(), 1)
		ON CONFLICT (workspace_id) DO UPDATE SET status = EXCLUDED.status, reason = '', transition_version = 1`, f.tenant, status); err != nil {
		f.Fatal(err)
	}
}

func (f *freeTextRows) gitDelivery() string {
	id := f.name("gwd")
	f.seed("git_webhook_deliveries", "id", id, "key_class", GitWebhookReplayKeyGitHub, "digest", id, "body", []byte("{}"), "claim_generation", 1, "claimed_at", time.Now())
	f.Cleanup(func() { _, _ = f.st.Pool.Exec(f.ctx, `DELETE FROM git_webhook_deliveries WHERE id = $1`, id) })
	return id
}

// usageReject writes one rejected usage row through the exporter and returns
// its transaction.
func (f *freeTextRows) usageReject() (string, string, error) {
	transaction, service, window := f.name("txn"), f.name("srv"), time.Now().UTC().Truncate(time.Hour)
	f.seed("usage_hourly", "workspace_id", f.tenant, "service_id", service, "kind", UsageKindEgressBytes, "window_start", window,
		"billing_export_transaction_id", transaction, "billing_export_state", "pending")
	f.Cleanup(func() {
		_, _ = f.st.Pool.Exec(f.ctx, `DELETE FROM billing_export_issues WHERE transaction_id = $1`, transaction)
	})
	return transaction, service, f.st.RecordUsageExportResult(f.ctx, nil, []UsageExportReject{{
		Attempt: UsageExportAttempt{TransactionID: transaction, Row: HourlyRow{
			WorkspaceID: f.tenant, ServiceID: service, Kind: UsageKindEgressBytes, ResourceKind: ResourceKindService, WindowStart: window,
		}},
		Code: unstorable, Message: unstorable,
	}}, time.Now())
}

// wrote is where a case's writer left its text: a condition per table.
type wrote map[string]string

func is(column, value string) string { return column + " = '" + value + "'" }

func by(column, value string, tables ...string) wrote {
	w := make(wrote)
	for _, table := range tables {
		w[table] = is(column, value)
	}
	return w
}

func byID(table, id string) wrote { return by("id", id, table) }

// rowsWritten turns a writer that says whether it changed a row into an error
// when it did not.
func rowsWritten(changed bool, err error) error {
	if err == nil && !changed {
		return errors.New("the writer changed no row")
	}
	return err
}

// freeTextWriters calls each writer of freeText with unstorable text, and says
// which columns it wrote.
var freeTextWriters = []struct {
	writer, columns string
	write           func(f *freeTextRows) (wrote, error)
}{
	{"FailAccountDeletion", "account_deletions.last_error", func(f *freeTextRows) (wrote, error) {
		subject := f.name("user")
		f.seed("account_deletions", "subject", subject, "deleted_marker", subject)
		f.Cleanup(func() { _, _ = f.st.Pool.Exec(f.ctx, `DELETE FROM account_deletions WHERE subject = $1`, subject) })
		return by("subject", subject, "account_deletions"), f.st.FailAccountDeletion(f.ctx, subject, unstorable)
	}},
	{"SettleRun", "agent_automation_runs.error", func(f *freeTextRows) (wrote, error) {
		id, at := f.name("aut"), time.Now().UTC().Truncate(time.Second)
		f.seed("agent_automations", "id", id, "workspace_id", f.tenant, "name", id, "created_by", "u", "template", []byte(`{}`), "triggers", []byte(`[]`))
		f.seed("agent_automation_runs", "automation_id", id, "fire_at", at, "outcome", AutomationRunClaimed)
		_, err := f.st.SettleRun(f.ctx, id, at, AutomationRunFailedCreate, "", unstorable)
		return by("automation_id", id, "agent_automation_runs"), err
	}},
	{"SettleAgentModelCharge", "agent_model_threshold_charges.failure", func(f *freeTextRows) (wrote, error) {
		invoice := f.name("in")
		_, err := f.st.SettleAgentModelCharge(f.ctx, f.charge(invoice), AgentModelChargeSettlement{Status: AgentModelChargeFailed, Failure: unstorable, At: time.Now()})
		return by("invoice_id", invoice, "agent_model_threshold_charges"), err
	}},
	{"SettleAgentModelChargeInvoice", "agent_model_threshold_charges.failure", func(f *freeTextRows) (wrote, error) {
		invoice := f.name("in")
		f.charge(invoice)
		_, found, err := f.st.SettleAgentModelChargeInvoice(f.ctx, invoice, AgentModelChargeSettlement{Status: AgentModelChargeFailed, Failure: unstorable, At: time.Now()})
		return by("invoice_id", invoice, "agent_model_threshold_charges"), rowsWritten(found, err)
	}},
	{"FailAgentRepoEnvironmentBuild", "agent_repo_environment_builds.failure_reason agent_repo_environment_builds.steps", func(f *freeTextRows) (wrote, error) {
		id := f.repoBuild()
		return byID("agent_repo_environment_builds", id), rowsWritten(f.st.FailAgentRepoEnvironmentBuild(f.ctx, id, "setup_failed", unstorable, unstorableJSON()))
	}},
	{"SucceedAgentRepoEnvironmentBuild", "agent_repo_environment_builds.steps", func(f *freeTextRows) (wrote, error) {
		id := f.repoBuild()
		return byID("agent_repo_environment_builds", id), rowsWritten(f.st.SucceedAgentRepoEnvironmentBuild(f.ctx, id, AgentRepoEnvironmentBuildImage{Digest: "d", Steps: unstorableJSON()}))
	}},
	{"BeginAgentAttachment", "agent_session_attachments.name", func(f *freeTextRows) (wrote, error) {
		id := f.name("att")
		return byID("agent_session_attachments", id), f.st.BeginAgentAttachment(f.ctx, AgentAttachment{
			ID: id, WorkspaceID: f.tenant, SessionID: f.session("running"), Turn: 1, Direction: AgentAttachmentOutput, Name: unstorable, MediaType: "text/plain", ObjectKey: id, CreatedBy: "u",
		})
	}},
	{"QueueAgentSessionFeedback", "agent_session_feedback.body", func(f *freeTextRows) (wrote, error) {
		id := f.session("running")
		return by("session_id", id, "agent_session_feedback"), rowsWritten(f.st.QueueAgentSessionFeedback(f.ctx, AgentSessionFeedback{
			SessionID: id, SourceKey: "k", Kind: FeedbackPRComment, Actor: "a", Body: unstorable,
		}))
	}},
	{"DropFeedback", "agent_session_feedback.dropped_reason", func(f *freeTextRows) (wrote, error) {
		id := f.session("running")
		f.seed("agent_session_feedback", "session_id", id, "source_key", "k", "kind", FeedbackPRComment, "actor", "a", "body", "b")
		return by("session_id", id, "agent_session_feedback"), f.st.DropFeedback(f.ctx, id, []string{"k"}, unstorable)
	}},
	{"ReleaseQueuedAgentMessage", "agent_session_queued_messages.blocked_reason", func(f *freeTextRows) (wrote, error) {
		id := f.message()
		return byID("agent_session_queued_messages", id), f.st.ReleaseQueuedAgentMessage(f.ctx, id, unstorable)
	}},
	{"DropQueuedAgentMessage", "agent_session_queued_messages.dropped_reason", func(f *freeTextRows) (wrote, error) {
		id := f.message()
		return byID("agent_session_queued_messages", id), f.st.DropQueuedAgentMessage(f.ctx, id, unstorable)
	}},
	{"AppendAgentSessionTranscript", "agent_session_transcripts.part agent_session_tool_outputs.output", func(f *freeTextRows) (wrote, error) {
		id := f.session("running")
		return by("session_id", id, "agent_session_transcripts", "agent_session_tool_outputs"), f.st.AppendAgentSessionTranscript(f.ctx, id, []AgentSessionTranscriptPart{{
			PartIndex: 1, Turn: 1, Part: json.RawMessage(unstorable),
			FullOutputs: []agenttranscript.FullOutput{{ToolCallID: "t", Field: agenttranscript.FieldOutput, Text: unstorable}},
		}})
	}},
	{"MergeAgentSessionTranscriptItems", "agent_session_transcripts.part", func(f *freeTextRows) (wrote, error) {
		id := f.session("running")
		_, err := f.st.MergeAgentSessionTranscriptItems(f.ctx, id, TranscriptItemMerge{Turn: 1, Quota: 1 << 20, Items: []AgentSessionTranscriptPart{{PartIndex: 1, Part: json.RawMessage(unstorable)}}})
		return by("session_id", id, "agent_session_transcripts"), err
	}},
	{"CreateAgentSession", "agent_session_turns.prompt agent_sessions.agent_config", func(f *freeTextRows) (wrote, error) {
		session, err := f.st.CreateAgentSession(f.ctx, AgentSession{WorkspaceID: f.tenant, Repo: "acme/web", CreatedBy: "u", AgentConfig: unstorableJSON(), InitialPrompt: unstorable})
		return wrote{"agent_session_turns": is("session_id", session.ID), "agent_sessions": is("id", session.ID)}, err
	}},
	{"BeginAgentSessionTurn", "agent_session_turns.prompt", func(f *freeTextRows) (wrote, error) {
		id := f.session("completed")
		_, err := f.st.BeginAgentSessionTurn(f.ctx, id, unstorable, "", "redispatching", "redispatching", AgentAttachmentBinding{}, AgentTurnOutput{}, nil, nil, nil, "")
		return wrote{"agent_session_turns": "turn = 2 AND session_id = '" + id + "'"}, err
	}},
	{"RecordAgentSessionResult", "agent_session_turns.result", func(f *freeTextRows) (wrote, error) {
		id := f.session("running")
		return by("session_id", id, "agent_session_turns"), rowsWritten(f.st.RecordAgentSessionResult(f.ctx, id, 1, unstorableJSON(), true))
	}},
	{"RedactAgentSessionResult", "agent_session_turns.result", func(f *freeTextRows) (wrote, error) {
		id := f.session("completed")
		if _, err := f.st.Pool.Exec(f.ctx, `UPDATE agent_session_turns SET result = '{}' WHERE session_id = $1`, id); err != nil {
			return nil, err
		}
		return by("session_id", id, "agent_session_turns"), f.st.RedactAgentSessionResult(f.ctx, id, 1, json.RawMessage(`{}`), unstorableJSON())
	}},
	{"SetAgentSessionTurnStartNote", "agent_session_turns.start_note", func(f *freeTextRows) (wrote, error) {
		id := f.session("running")
		return by("session_id", id, "agent_session_turns"), f.st.SetAgentSessionTurnStartNote(f.ctx, id, 1, unstorable)
	}},
	{"CompleteAgentSessionTurn", "agent_session_turns.truncation_reason", func(f *freeTextRows) (wrote, error) {
		id := f.session("running")
		return by("session_id", id, "agent_session_turns"), f.st.CompleteAgentSessionTurn(f.ctx, id, 1, false, true, unstorable)
	}},
	{"MarkAgentSessionTurnHarvestFailed", "agent_session_turns.truncation_reason", func(f *freeTextRows) (wrote, error) {
		id := f.session("running")
		return by("session_id", id, "agent_session_turns"), f.st.MarkAgentSessionTurnHarvestFailed(f.ctx, id, 1, unstorable)
	}},
	{"AbandonAgentDispatch", "agent_sessions.failure_reason agent_session_turns.truncation_reason", func(f *freeTextRows) (wrote, error) {
		id := f.session("creating")
		f.seed("agent_session_dispatches", "session_id", id, "turn", 1, "workspace_id", f.tenant)
		_, err := f.st.AbandonAgentDispatch(f.ctx, AgentDispatch{SessionID: id, Turn: 1, WorkspaceID: f.tenant}, time.Now(), AgentSessionFailure{Reason: unstorable})
		return wrote{"agent_sessions": is("id", id), "agent_session_turns": is("session_id", id)}, err
	}},
	{"HoldAgentSessionSandbox", "agent_sessions.failure_reason agent_session_turns.truncation_reason", func(f *freeTextRows) (wrote, error) {
		id := f.session("redispatching")
		f.seed("agent_session_turns", "session_id", id, "turn", 2, "prompt", "p")
		if _, err := f.st.Pool.Exec(f.ctx, `UPDATE agent_sessions SET turns = 2 WHERE id = $1`, id); err != nil {
			return nil, err
		}
		_, err := f.st.HoldAgentSessionSandbox(f.ctx, id, 2, f.name("sbx"), AgentSessionFailure{Reason: unstorable}, time.Now())
		return wrote{"agent_sessions": is("id", id), "agent_session_turns": "turn = 2 AND session_id = '" + id + "'"}, err
	}},
	{"FinalizeAgentSession", "agent_sessions.delivery_note agent_sessions.failure_reason", func(f *freeTextRows) (wrote, error) {
		id := f.session("running")
		_, _, err := f.st.FinalizeAgentSession(f.ctx, id, 1, "failed", "", unstorable, unstorable)
		return byID("agent_sessions", id), err
	}},
	{"SetAgentSessionCancelCause", "agent_sessions.failure_reason", func(f *freeTextRows) (wrote, error) {
		id := f.session("canceled")
		return byID("agent_sessions", id), f.st.SetAgentSessionCancelCause(f.ctx, id, unstorable, "")
	}},
	{"EnqueueAlertEmails", "alert_email_streams.detail", func(f *freeTextRows) (wrote, error) {
		subject := f.name("user")
		f.seed("tenant_members", "tenant_id", f.tenant, "subject", subject, "role", "developer")
		return by("tenant_id", f.tenant, "alert_email_streams"), f.st.EnqueueAlertEmails(f.ctx, "", []AlertEmailItem{{
			TenantID: f.tenant, Subject: subject, SourceKey: f.name("k"), ResourceID: "srv", Event: AlertEmailServerFailed, Detail: unstorable, OccurredAt: time.Now(),
		}}, time.Hour, time.Time{}, "")
	}},
	{"Record", "audit_events.user_agent", func(f *freeTextRows) (wrote, error) {
		verb := f.name("test")
		return by("verb", verb, "audit_events"), f.st.Record(f.ctx, core.AuditEvent{
			Caller: "u", CallerMethod: core.MethodSession, Verb: verb, Resource: core.WorkspaceObject(f.tenant), Outcome: core.AuditAllowed, At: time.Now(), UserAgent: unstorable,
		})
	}},
	{"RecordUsageExportResult", "usage_hourly.billing_export_error usage_hourly.billing_export_error_code billing_export_issues.error_code billing_export_issues.error_message", func(f *freeTextRows) (wrote, error) {
		transaction, service, err := f.usageReject()
		return wrote{"usage_hourly": is("service_id", service), "billing_export_issues": is("transaction_id", transaction)}, err
	}},
	{"ResolveBillingExportIssue", "billing_export_issues.reason audit_events.billing_override_reason", func(f *freeTextRows) (wrote, error) {
		transaction, _, err := f.usageReject()
		if err != nil {
			return nil, err
		}
		_, err = f.st.ResolveBillingExportIssue(f.ctx, transaction, "mark_repaired", "operator", unstorable, time.Now())
		return wrote{"billing_export_issues": is("transaction_id", transaction), "audit_events": "target = 'billing_export:" + transaction + "'"}, err
	}},
	{"ExtendBillingGrace", "billing_lifecycles.reason audit_events.billing_override_reason", func(f *freeTextRows) (wrote, error) {
		f.lifecycle(BillingGrace)
		_, err := f.st.ExtendBillingGrace(f.ctx, f.tenant, time.Hour, "operator", unstorable, time.Now())
		return wrote{
			"billing_lifecycles": is("workspace_id", f.tenant),
			"audit_events":       "verb = '" + core.AuditVerbBillingGraceExtended + "' AND workspace_id = '" + f.tenant + "'",
		}, err
	}},
	{"ForceBillingRecovery", "billing_lifecycles.reason", func(f *freeTextRows) (wrote, error) {
		f.lifecycle(BillingEnforced)
		_, err := f.st.ForceBillingRecovery(f.ctx, f.tenant, "operator", unstorable, time.Now())
		return by("workspace_id", f.tenant, "billing_lifecycles"), err
	}},
	{"SetBillingException", "billing_lifecycles.reason billing_notifications.reason", func(f *freeTextRows) (wrote, error) {
		f.lifecycle(BillingHealthy)
		changed, _, err := f.st.SetBillingException(f.ctx, f.tenant, BillingComped, true, "operator", unstorable, time.Now())
		return by("workspace_id", f.tenant, "billing_lifecycles", "billing_notifications"), rowsWritten(changed, err)
	}},
	{"FailBillingLifecycleWork", "billing_lifecycles.last_error", func(f *freeTextRows) (wrote, error) {
		f.lifecycle(BillingEnforcing)
		return by("workspace_id", f.tenant, "billing_lifecycles"), f.st.FailBillingLifecycleWork(f.ctx, f.tenant, 1, unstorable, time.Now(), time.Now())
	}},
	{"FailBillingNotification", "billing_notifications.last_error", func(f *freeTextRows) (wrote, error) {
		f.seed("billing_notifications", "workspace_id", f.tenant, "transition_version", 99, "status", BillingGrace)
		return wrote{"billing_notifications": "transition_version = 99 AND workspace_id = '" + f.tenant + "'"}, f.st.FailBillingNotification(f.ctx, f.tenant, 99, unstorable, time.Now())
	}},
	{"CompleteBlueprintAutoSyncIntent", "blueprint_auto_sync_intents.error_message", func(f *freeTextRows) (wrote, error) {
		id := f.intent()
		return byID("blueprint_auto_sync_intents", id), f.st.CompleteBlueprintAutoSyncIntent(f.ctx, id, 1, unstorable)
	}},
	{"FailBlueprintAutoSyncIntent", "blueprint_auto_sync_intents.error_message", func(f *freeTextRows) (wrote, error) {
		id := f.intent()
		return byID("blueprint_auto_sync_intents", id), f.st.FailBlueprintAutoSyncIntent(f.ctx, id, 1, unstorable)
	}},
	{"InsertBlueprintSync", "blueprint_syncs.commit_message blueprint_syncs.error_message blueprint_syncs.note", func(f *freeTextRows) (wrote, error) {
		run, err := f.st.InsertBlueprintSync(f.ctx, BlueprintSync{BlueprintID: f.blueprint().ID, State: BlueprintSyncStateError, StartedAt: time.Now(), CommitMessage: unstorable, Note: unstorable, ErrorMessage: new(unstorable)})
		return byID("blueprint_syncs", run.ID), err
	}},
	{"InsertPlannedBlueprintSync", "blueprint_syncs.commit_message blueprint_syncs.error_message blueprint_syncs.note blueprint_syncs.plan_actions blueprint_syncs.error_notices", func(f *freeTextRows) (wrote, error) {
		run, err := f.st.InsertPlannedBlueprintSync(f.ctx, PlannedBlueprintSync{
			BlueprintSync: BlueprintSync{BlueprintID: f.blueprint().ID, State: BlueprintSyncStateError, StartedAt: time.Now(), CommitMessage: unstorable, Note: unstorable, ErrorMessage: new(unstorable)},
			Path:          "render.yaml", PlanActions: unstorableJSON(), Notices: unstorableJSON(),
		})
		return byID("blueprint_syncs", run.ID), err
	}},
	{"AdmitBlueprintSyncRun", "blueprint_syncs.commit_message blueprint_syncs.note", func(f *freeTextRows) (wrote, error) {
		_, run := f.admitted(BlueprintSync{CommitMessage: unstorable, Note: unstorable})
		return byID("blueprint_syncs", run.ID), nil
	}},
	{"UpdateBlueprintSync", "blueprint_syncs.error_message", func(f *freeTextRows) (wrote, error) {
		_, run := f.admitted(BlueprintSync{})
		_, err := f.st.UpdateBlueprintSync(f.ctx, run.ID, BlueprintSyncStateError, nil, new(unstorable))
		return byID("blueprint_syncs", run.ID), err
	}},
	{"CompleteBlueprintSync", "blueprint_syncs.error_message", func(f *freeTextRows) (wrote, error) {
		b, run := f.admitted(BlueprintSync{})
		_, err := f.st.CompleteBlueprintSync(f.ctx, b.ID, f.tenant, run.ID, run.ExecutionGeneration, BlueprintSyncStateError, time.Now(), new(unstorable))
		return byID("blueprint_syncs", run.ID), err
	}},
	{"FailAdmittedSync", "blueprint_syncs.error_message", func(f *freeTextRows) (wrote, error) {
		b, run := f.admitted(BlueprintSync{})
		return byID("blueprint_syncs", run.ID), f.st.FailAdmittedSync(f.ctx, b.ID, f.tenant, run.ID, run.ExecutionGeneration, time.Now(), new(unstorable), "")
	}},
	{"AbandonBlueprintSync", "blueprint_syncs.error_message", func(f *freeTextRows) (wrote, error) {
		_, run := f.admitted(BlueprintSync{})
		return byID("blueprint_syncs", run.ID), rowsWritten(f.st.AbandonBlueprintSync(f.ctx, run.ID, time.Now(), unstorable))
	}},
	{"SetBlueprintSyncNote", "blueprint_syncs.note", func(f *freeTextRows) (wrote, error) {
		_, run := f.admitted(BlueprintSync{})
		return byID("blueprint_syncs", run.ID), f.st.SetBlueprintSyncNote(f.ctx, run.ID, unstorable)
	}},
	{"RecordBlueprintSyncPlan", "blueprint_syncs.plan_actions", func(f *freeTextRows) (wrote, error) {
		_, run := f.admitted(BlueprintSync{})
		return byID("blueprint_syncs", run.ID), f.st.RecordBlueprintSyncPlan(f.ctx, run.ID, unstorableJSON())
	}},
	{"RecordBlueprintSyncActionStates", "blueprint_syncs.action_states", func(f *freeTextRows) (wrote, error) {
		_, run := f.admitted(BlueprintSync{})
		return byID("blueprint_syncs", run.ID), f.st.RecordBlueprintSyncActionStates(f.ctx, run.ID, unstorableJSON())
	}},
	{"RecordObservedDatastoreState", "datastore_event_facts.backup_error", func(f *freeTextRows) (wrote, error) {
		id, at := f.name("dpg"), time.Now().UTC()
		state := ObservedDatastoreState{DatastoreID: id, WorkspaceID: f.tenant, Kind: DatastoreKindPostgres, At: at}
		if _, err := f.st.RecordObservedDatastoreState(f.ctx, state); err != nil {
			return nil, err
		}
		state.At, state.LastBackupName, state.LastBackupPhase, state.LastBackupAt, state.LastBackupError = at.Add(time.Second), id+"-b1", "failed", at, unstorable
		_, err := f.st.RecordObservedDatastoreState(f.ctx, state)
		return wrote{"datastore_event_facts": "backup_error <> '' AND datastore_id = '" + id + "'"}, err
	}},
	{"CreateApp", "deploys.commit_message", func(f *freeTextRows) (wrote, error) {
		app, err := f.st.CreateApp(f.ctx, App{
			TenantID: f.tenant, Name: f.name("web"), Repo: "https://example.com/acme/web.git", Branch: "main", Port: 80, Replicas: 1, Tier: "free",
			FirstDeployCommit: CommitInfo{Hash: "c", Message: unstorable},
		})
		return by("app_id", app.ID, "deploys"), err
	}},
	{"CreateDeploy", "deploys.commit_message deploys.trigger_user_agent", func(f *freeTextRows) (wrote, error) {
		ctx := core.WithRequestOrigin(core.WithIdentity(f.ctx, core.Identity{Subject: "u", Method: core.MethodOAuth2}), core.RequestOrigin{UserAgent: unstorable})
		deploy, err := f.st.CreateDeploy(ctx, f.app(), TriggerAPI, "", 2, CommitInfo{Hash: "c", Message: unstorable}, "u")
		return byID("deploys", deploy.ID), err
	}},
	{"CreateAwaitingBuildDeploy", "deploys.commit_message", func(f *freeTextRows) (wrote, error) {
		deploy, err := f.st.CreateAwaitingBuildDeploy(f.ctx, f.app(), TriggerAPI, f.name("bld"), CommitInfo{Hash: "c", Message: unstorable}, "")
		return byID("deploys", deploy.ID), err
	}},
	{"CreateDeploy from a waiting build", "deploys.commit_message", func(f *freeTextRows) (wrote, error) {
		id, app := f.deployOf(DeployCreated, "awaiting_build", true, "build_id", f.name("bld"))
		_, err := f.st.CreateDeploy(WithAwaitingBuildDeploy(f.ctx, id), app, TriggerAPI, "img", 2, CommitInfo{Hash: "c", Message: unstorable}, "")
		return byID("deploys", id), err
	}},
	{"CreateDeploy from a deferred deploy", "deploys.commit_message", func(f *freeTextRows) (wrote, error) {
		id, app := f.deployOf(DeployQueued, "overlap_pending", true, "restart_deferred", true)
		_, err := f.st.CreateDeploy(WithDeferredDeploy(f.ctx, id), app, TriggerAPI, "img", 2, CommitInfo{Hash: "c", Message: unstorable}, "")
		return byID("deploys", id), err
	}},
	{"CreateRollbackDeploy", "deploys.commit_message", func(f *freeTextRows) (wrote, error) {
		deploy, err := f.st.CreateRollbackDeploy(f.ctx, f.app(), "img", "img", f.name("dep"), 2, CommitInfo{Hash: "c", Message: unstorable}, "")
		return byID("deploys", deploy.ID), err
	}},
	{"CancelAwaitingBuildDeploy", "deploys.cancel_reason", func(f *freeTextRows) (wrote, error) {
		id := f.deploy(DeployCreated, "awaiting_build", true, "build_id", f.name("bld"))
		return byID("deploys", id), rowsWritten(f.st.CancelAwaitingBuildDeploy(f.ctx, id, unstorable, DeployCanceler{}))
	}},
	{"CancelDeferredDeploy", "deploys.cancel_reason", func(f *freeTextRows) (wrote, error) {
		id := f.deploy(DeployQueued, "overlap_pending", true, "restart_deferred", true)
		return byID("deploys", id), rowsWritten(f.st.CancelDeferredDeploy(f.ctx, id, unstorable, DeployCanceler{}))
	}},
	{"CloseBuildAwaitingDeploys", "deploys.failure_reason", func(f *freeTextRows) (wrote, error) {
		build := f.name("bld")
		id := f.deploy(DeployCreated, "awaiting_build", true, "build_id", build)
		n, err := f.st.CloseBuildAwaitingDeploys(f.ctx, build, DeployBuildFailed, unstorable, "")
		return byID("deploys", id), rowsWritten(n == 1, err)
	}},
	{"CloseBuildAwaitingDeploys for a canceled build", "deploys.cancel_reason", func(f *freeTextRows) (wrote, error) {
		build := f.name("bld")
		id := f.deploy(DeployCreated, "awaiting_build", true, "build_id", build)
		n, err := f.st.CloseBuildAwaitingDeploys(f.ctx, build, DeployCanceled, "", unstorable)
		return byID("deploys", id), rowsWritten(n == 1, err)
	}},
	{"TransitionDeploy", "deploys.failure_reason deploys.cancel_reason deploys.end_eviction_reason service_event_facts.message", func(f *freeTextRows) (wrote, error) {
		id := f.deploy(DeployUpdateInProgress)
		return wrote{"deploys": is("id", id), "service_event_facts": is("deploy_id", id)},
			rowsWritten(f.st.TransitionDeploy(f.ctx, id, DeployUpdateFailed, RanImage{}, unstorable, EventReasonImagePullBackoff, unstorable, nil, DeployEnd{EvictionReason: unstorable}))
	}},
	{"InsertServiceEventFact", "service_event_facts.message", func(f *freeTextRows) (wrote, error) {
		key := f.name("fact")
		return by("source_key", key, "service_event_facts"), rowsWritten(f.st.InsertServiceEventFact(f.ctx, ServiceEventFact{
			SourceKey: key, AppID: f.app(), Type: EventFactImagePullFailed, At: time.Now(), Message: unstorable,
		}))
	}},
	{"SetDeployCloneLines", "deploys.clone_checkout_output", func(f *freeTextRows) (wrote, error) {
		id, at := f.deploy(DeployBuildInProgress), time.Now()
		return byID("deploys", id), f.st.SetDeployCloneLines(f.ctx, id, DeployCloneLines{Writer: appv1alpha1.CloneLinesBuild, StartedAt: &at, CheckedOutAt: &at, CheckoutOutput: unstorable})
	}},
	{"SetDeployStallReason", "deploys.stall_reason", func(f *freeTextRows) (wrote, error) {
		id := f.deploy(DeployUpdateInProgress)
		return byID("deploys", id), f.st.SetDeployStallReason(f.ctx, id, unstorable, time.Time{})
	}},
	{"AddDeployQueuedWait", "deploys.queued_waits", func(f *freeTextRows) (wrote, error) {
		id := f.deploy(DeployQueued)
		return byID("deploys", id), f.st.AddDeployQueuedWait(f.ctx, id, DeployQueuedWait{Reason: "r", Message: unstorable})
	}},
	{"SetDeployRollbackRuntime", "deploys.rollback_runtime_note", func(f *freeTextRows) (wrote, error) {
		id := f.deploy(DeployUpdateInProgress)
		return byID("deploys", id), f.st.SetDeployRollbackRuntime(f.ctx, id, unstorable)
	}},
	{"SetDeployUnpublished", "deploys.unpublished_files", func(f *freeTextRows) (wrote, error) {
		id := f.deploy(DeployUpdateInProgress)
		return byID("deploys", id), f.st.SetDeployUnpublished(f.ctx, id, DeployUnpublished{Files: []DeployUnpublishedFile{{Path: unstorable, Reason: "r"}}})
	}},
	{"SetDeployRollout", "deploys.rollout_command", func(f *freeTextRows) (wrote, error) {
		id, at := f.deploy(DeployUpdateInProgress), time.Now()
		return byID("deploys", id), f.st.SetDeployRollout(f.ctx, id, DeployRollout{StartedAt: &at, Command: unstorable})
	}},
	{"SetDeployPreDeployRun", "deploys.pre_deploy_command", func(f *freeTextRows) (wrote, error) {
		id, at := f.deploy(DeployUpdateInProgress), time.Now()
		return byID("deploys", id), f.st.SetDeployPreDeployRun(f.ctx, id, DeployPreDeployRun{StartedAt: &at, Command: unstorable})
	}},
	{"RecordDomainVerificationAttempt", "domains.verification_reason", func(f *freeTextRows) (wrote, error) {
		id, app := f.name("cdm"), f.app()
		f.seed("domains", "id", id, "app_id", app, "host", id+".example.com", "claim_state", "pending")
		return byID("domains", id), f.st.RecordDomainVerificationAttempt(f.ctx, app, id, time.Now(), unstorable)
	}},
	{"DeclareEgressAttackWindow", "egress_attack_windows.actor egress_attack_windows.reason egress_attack_window_changes.actor egress_attack_window_changes.reason", func(f *freeTextRows) (wrote, error) {
		window, err := f.declareAttack(unstorable)
		return wrote{"egress_attack_windows": is("id", window.ID), "egress_attack_window_changes": is("window_id", window.ID)}, err
	}},
	{"WithdrawEgressAttackWindow", "egress_attack_windows.withdrawn_by egress_attack_windows.withdraw_reason", func(f *freeTextRows) (wrote, error) {
		window, err := f.declareAttack("why")
		if err != nil {
			return nil, err
		}
		_, changed, err := f.st.WithdrawEgressAttackWindow(f.ctx, f.tenant, window.ID, unstorable, unstorable, time.Now())
		return byID("egress_attack_windows", window.ID), rowsWritten(changed, err)
	}},
	{"SetEnvironmentACL", "environments.ip_allow_list", func(f *freeTextRows) (wrote, error) {
		project, id := f.name("prj"), f.name("env")
		f.seed("projects", "id", project, "tenant_id", f.tenant, "name", project)
		f.seed("environments", "id", id, "tenant_id", f.tenant, "project_id", project, "name", id)
		return byID("environments", id), f.st.SetEnvironmentACL(f.ctx, id, core.ProtectedStatusUnprotected, false, []core.IPAllowListEntry{{CIDRBlock: "203.0.113.0/24", Description: unstorable}})
	}},
	{"SetWorkspaceIPAllowList", "workspace_ip_allow_lists.ip_allow_list", func(f *freeTextRows) (wrote, error) {
		return by("tenant_id", f.tenant, "workspace_ip_allow_lists"), f.st.SetWorkspaceIPAllowList(f.ctx, f.tenant, []core.IPAllowListEntry{{CIDRBlock: "203.0.113.0/24", Description: unstorable}})
	}},
	{"RetryGitWebhookDelivery", "git_webhook_deliveries.last_error", func(f *freeTextRows) (wrote, error) {
		id := f.gitDelivery()
		return byID("git_webhook_deliveries", id), f.st.RetryGitWebhookDelivery(f.ctx, id, 1, time.Now().Add(time.Hour), unstorable)
	}},
	{"FailGitWebhookDelivery", "git_webhook_deliveries.last_error", func(f *freeTextRows) (wrote, error) {
		id := f.gitDelivery()
		return byID("git_webhook_deliveries", id), f.st.FailGitWebhookDelivery(f.ctx, id, 1, unstorable)
	}},
	{"ObserveJob", "jobs.reason", func(f *freeTextRows) (wrote, error) {
		id := f.name("job")
		f.seed("jobs", "id", id, "tenant_id", f.tenant, "service_name", "web", "start_command", "true", "status", JobPending)
		_, err := f.st.ObserveJob(f.ctx, id, JobFailed, nil, nil, unstorable)
		return byID("jobs", id), err
	}},
	{"FailRoleReconciliation", "membership_role_reconciliations.last_error", func(f *freeTextRows) (wrote, error) {
		subject := f.name("user")
		f.seed("tenant_members", "tenant_id", f.tenant, "subject", subject, "role", "developer")
		f.seed("membership_role_reconciliations", "tenant_id", f.tenant, "subject", subject, "role", "developer")
		return by("subject", subject, "membership_role_reconciliations"), f.st.FailRoleReconciliation(f.ctx, f.tenant, subject, "developer", unstorable)
	}},
	{"UpsertNotificationSlackConnection", "notification_slack_connections.team_name notification_slack_connections.channel_name", func(f *freeTextRows) (wrote, error) {
		return by("workspace_id", f.tenant, "notification_slack_connections"), f.st.UpsertNotificationSlackConnection(f.ctx, NotificationSlackConnection{
			WorkspaceID: f.tenant, TeamID: "T", TeamName: unstorable, ChannelID: "C", ChannelName: unstorable, CreatedBy: "u",
		})
	}},
	{"FailSandboxBuild", "sandbox_builds.failure_reason", func(f *freeTextRows) (wrote, error) {
		id := f.sandboxBuild()
		return byID("sandbox_builds", id), f.st.FailSandboxBuild(f.ctx, id, "unsupported_platform", unstorable)
	}},
	{"CreateSandboxBuild", "sandbox_builds.working_dir", func(f *freeTextRows) (wrote, error) {
		build, created, err := f.st.CreateSandboxBuild(f.ctx, NewSandboxBuild{WorkspaceID: f.tenant, SandboxGroupID: f.sandboxGroup(), Name: "n", SourceDigest: "d", WorkingDir: new(unstorable)}, 0)
		return byID("sandbox_builds", build.ID), rowsWritten(created, err)
	}},
	{"SetSandboxBuildWorkingDir", "sandbox_builds.working_dir", func(f *freeTextRows) (wrote, error) {
		id := f.sandboxBuild()
		return byID("sandbox_builds", id), f.st.SetSandboxBuildWorkingDir(f.ctx, id, unstorable)
	}},
	{"RecordSandboxExecution", "sandbox_executions.command", func(f *freeTextRows) (wrote, error) {
		id := f.name("sbe")
		return byID("sandbox_executions", id), f.st.RecordSandboxExecution(f.ctx, SandboxExecution{ID: id, WorkspaceID: f.tenant, SandboxID: "s", Type: "runs", Operation: "sync", Command: unstorable, Subject: "u", StartedAt: time.Now()})
	}},
	{"SetSandboxExecutionCommand", "sandbox_executions.command", func(f *freeTextRows) (wrote, error) {
		id := f.name("sbe")
		f.seed("sandbox_executions", "id", id, "workspace_id", f.tenant, "sandbox_id", "s", "type", "runs", "operation", "session", "subject", "u", "started_at", time.Now())
		return byID("sandbox_executions", id), f.st.SetSandboxExecutionCommand(f.ctx, f.tenant, id, unstorable)
	}},
	{"FailSandboxSnapshot", "sandbox_snapshots.error", func(f *freeTextRows) (wrote, error) {
		id := f.name("sbs")
		f.seed("sandbox_snapshots", "id", id, "workspace_id", f.tenant, "sandbox_group_id", f.sandboxGroup(), "source_sandbox_id", "s", "source_ref", "r", "plan", "p",
			"network_policy", []byte(`{}`), "timeout_seconds", 0, "idle_timeout_seconds", 0, "ttl_seconds", 0, "status", SandboxSnapshotCreating)
		return byID("sandbox_snapshots", id), rowsWritten(f.st.FailSandboxSnapshot(f.ctx, id, unstorable))
	}},
	{"CompleteWebhookAttempt", "webhook_deliveries.last_error webhook_deliveries.response_body webhook_delivery_attempts.transport_error webhook_delivery_attempts.response_body", func(f *freeTextRows) (wrote, error) {
		// Seeding the delivery makes its first attempt, under the same id.
		endpoint, delivery := f.name("whk"), ids.New(ids.WebhookDelivery)
		f.seed("webhook_endpoints", "id", endpoint, "tenant_id", f.tenant, "name", "n", "url", "https://example.com", "secret", "s", "event_types", []string{})
		f.seed("webhook_deliveries", "id", delivery, "endpoint_id", endpoint, "event_id", delivery, "event_type", "t", "payload", "{}", "next_attempt_at", time.Now().Add(time.Hour))
		return wrote{"webhook_deliveries": is("id", delivery), "webhook_delivery_attempts": is("id", delivery)}, rowsWritten(f.st.CompleteWebhookAttempt(f.ctx, WebhookAttemptCompletion{
			AttemptID: delivery, NextAttemptID: ids.New(ids.WebhookDelivery), TransportError: unstorable, ResponseBody: unstorable, CompletedAt: time.Now(), NextAttemptAt: time.Now().Add(time.Hour),
		}))
	}},
}

func (f *freeTextRows) declareAttack(text string) (EgressAttackWindow, error) {
	now := time.Now().UTC().Truncate(time.Hour)
	return f.st.DeclareEgressAttackWindow(f.ctx, EgressAttackWindowDeclaration{WorkspaceID: f.tenant, StartsAt: now, EndsAt: now.Add(time.Hour), Actor: text, Reason: text}, now)
}

// unstorableJSON is what a marshalled struct holds for unstorable text, as a
// value and as a key.
func unstorableJSON() json.RawMessage {
	raw, err := json.Marshal([]map[string]string{{"message": unstorable, "k\x00": ""}})
	if err != nil {
		panic(err)
	}
	return raw
}

func TestFreeTextWritersStoreUnstorableText(t *testing.T) {
	st := openLifecyclePG(t)
	tenant := lifecycleTenant(t, st, "free-text")

	missing := make(map[string]bool)
	for column, writers := range freeText {
		for _, writer := range strings.Fields(writers) {
			missing[column+" by "+writer] = true
		}
	}
	rows := &freeTextRows{st: st, ctx: context.Background(), tenant: tenant.ID}
	t.Cleanup(func() { _, _ = st.Pool.Exec(rows.ctx, `DELETE FROM audit_events WHERE workspace_id = $1`, tenant.ID) })
	for _, c := range freeTextWriters {
		method, _, _ := strings.Cut(c.writer, " ")
		for _, column := range strings.Fields(c.columns) {
			if _, ok := freeText[column]; !ok || !slices.Contains(strings.Fields(freeText[column]), method) {
				t.Errorf("%s has a case for %s, which freeText does not list", c.writer, column)
			}
			delete(missing, column+" by "+method)
		}
		t.Run(c.writer, func(t *testing.T) {
			rows.T = t
			where, err := c.write(rows)
			if err != nil {
				t.Fatalf("lost its row: %v", err)
			}
			for _, column := range strings.Fields(c.columns) {
				table, name, _ := strings.Cut(column, ".")
				var got string
				if err := st.Pool.QueryRow(rows.ctx, fmt.Sprintf("SELECT COALESCE(%s::text, '') FROM %s WHERE %s", name, table, where[table])).Scan(&got); err != nil {
					t.Errorf("read %s: %v", column, err)
				} else if !strings.Contains(strings.ReplaceAll(got, "\uFFFD", ""), stored) {
					t.Errorf("%s = %q, want %q in it", column, got, stored)
				}
			}
		})
	}
	for _, column := range slices.Sorted(maps.Keys(missing)) {
		t.Errorf("no case drives %s", column)
	}
}

// An App created before a Blueprint refused such a command keeps it. Its next
// deploy still gets the operator's records of the pre-deploy step and the
// rollout, which its log narrates.
func TestDeployOfAnAppHoldingUnstorableCommandsKeepsItsRecords(t *testing.T) {
	ctx, st := context.Background(), openLifecyclePG(t)
	tenant := lifecycleTenant(t, st, "held-command")
	app, err := st.CreateApp(ctx, App{TenantID: tenant.ID, Name: "web", Image: "img", Branch: "main", Port: 80, Replicas: 1, Tier: "free"})
	if err != nil {
		t.Fatal(err)
	}
	open, _, err := openDeployFor(ctx, st, app.ID)
	if err != nil {
		t.Fatal(err)
	}
	at := metav1.NowMicro()
	NewReconciler(nil, st).recordDeploy(ctx, DesiredApp{App: app}, open, &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Generation: open.Generation},
		Status: appv1alpha1.AppStatus{
			ObservedGeneration: open.Generation,
			ReleaseGeneration:  open.Generation,
			PreDeploy:          &appv1alpha1.PreDeployStatus{Generation: open.Generation, LaunchedAt: &at, Command: unstorable},
			ReleaseRollout:     &appv1alpha1.ReleaseRolloutStatus{Generation: open.Generation, StartedAt: at, Command: unstorable},
		},
	})
	got, err := st.GetDeploy(ctx, app.ID, open.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Rollout.StartedAt == nil || got.Rollout.Command != stored {
		t.Errorf("rollout = %+v, want its start and command %q", got.Rollout, stored)
	}
	if got.PreDeployRun.StartedAt == nil || got.PreDeployRun.Command != stored {
		t.Errorf("pre-deploy run = %+v, want its start and command %q", got.PreDeployRun, stored)
	}
}
