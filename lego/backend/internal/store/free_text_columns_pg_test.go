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
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// PostgreSQL refuses a NUL and invalid UTF-8 in text, and an escaped NUL in
// jsonb, so one such byte in a string loses the whole row (w27/m1142). Every
// text, text[] and jsonb column is therefore in one of three classes, and a
// migration that adds one says which:
//
//   - freeText can hold text bex neither wrote nor checked: a command, a commit
//     message, an error quoting another system. Its writers make it storable
//     (storable, storableJSON, core.BoundText), and each has a case in
//     TestFreeTextWritersStoreUnstorableText.
//   - checkedText is composed by bex, or refused at the API boundary when it
//     cannot be stored (core.InvalidTextCode, a Blueprint's compiler).
//   - idText names something or is one of a fixed set. A changed id could name
//     another row, so an id is refused (textBindable) and never cleaned.

// freeText maps each free-text column to the store methods that write it.
var freeText = map[string]string{
	"account_deletions.last_error":                 "FailAccountDeletion",
	"agent_automation_runs.error":                  "SettleRun",
	"agent_model_threshold_charges.failure":        "SettleAgentModelCharge SettleAgentModelChargeInvoice",
	"agent_repo_environment_builds.failure_reason": "FailAgentRepoEnvironmentBuild",
	"agent_repo_environment_builds.steps":          "FailAgentRepoEnvironmentBuild SucceedAgentRepoEnvironmentBuild",
	"agent_session_attachments.name":               "BeginAgentAttachment",
	"agent_session_feedback.body":                  "QueueAgentSessionFeedback",
	"agent_session_feedback.dropped_reason":        "DropFeedback",
	"agent_session_queued_messages.blocked_reason": "ReleaseQueuedAgentMessage",
	"agent_session_queued_messages.dropped_reason": "DropQueuedAgentMessage",
	"agent_session_tool_outputs.output":            "AppendAgentSessionTranscript",
	"agent_session_transcripts.part":               "AppendAgentSessionTranscript MergeAgentSessionTranscriptItems",
	"agent_session_turns.prompt":                   "CreateAgentSession BeginAgentSessionTurn",
	"agent_session_turns.result":                   "RecordAgentSessionResult RedactAgentSessionResult",
	"agent_session_turns.start_note":               "SetAgentSessionTurnStartNote",
	"agent_session_turns.truncation_reason":        "CompleteAgentSessionTurn MarkAgentSessionTurnHarvestFailed AbandonAgentDispatch HoldAgentSessionSandbox",
	"agent_sessions.agent_config":                  "CreateAgentSession",
	"agent_sessions.delivery_note":                 "FinalizeAgentSession",
	"agent_sessions.failure_reason":                "FinalizeAgentSession SetAgentSessionCancelCause AbandonAgentDispatch HoldAgentSessionSandbox",
	"alert_email_streams.detail":                   "EnqueueAlertEmails",
	"audit_events.billing_override_reason":         "ResolveBillingExportIssue ExtendBillingGrace",
	"audit_events.user_agent":                      "Record",
	"billing_export_issues.error_code":             "RecordUsageExportResult",
	"billing_export_issues.error_message":          "RecordUsageExportResult",
	"billing_export_issues.reason":                 "ResolveBillingExportIssue",
	"billing_lifecycles.last_error":                "FailBillingLifecycleWork",
	"billing_lifecycles.reason":                    "ExtendBillingGrace ForceBillingRecovery SetBillingException",
	"billing_notifications.last_error":             "FailBillingNotification",
	"billing_notifications.reason":                 "SetBillingException",
	"blueprint_auto_sync_intents.error_message":    "CompleteBlueprintAutoSyncIntent FailBlueprintAutoSyncIntent",
	"blueprint_syncs.action_states":                "RecordBlueprintSyncActionStates",
	"blueprint_syncs.commit_message":               "InsertBlueprintSync InsertPlannedBlueprintSync AdmitBlueprintSyncRun",
	"blueprint_syncs.error_message":                "InsertBlueprintSync InsertPlannedBlueprintSync UpdateBlueprintSync CompleteBlueprintSync FailAdmittedSync AbandonBlueprintSync",
	"blueprint_syncs.error_notices":                "InsertPlannedBlueprintSync",
	"blueprint_syncs.note":                         "InsertBlueprintSync InsertPlannedBlueprintSync AdmitBlueprintSyncRun SetBlueprintSyncNote",
	"blueprint_syncs.plan_actions":                 "InsertPlannedBlueprintSync RecordBlueprintSyncPlan",
	"datastore_event_facts.backup_error":           "RecordObservedDatastoreState",
	"deploys.cancel_reason":                        "CancelAwaitingBuildDeploy CancelDeferredDeploy CloseBuildAwaitingDeploys TransitionDeploy",
	"deploys.clone_checkout_output":                "SetDeployCloneLines",
	"deploys.commit_message":                       "CreateApp CreateDeploy CreateAwaitingBuildDeploy CreateRollbackDeploy",
	"deploys.end_eviction_reason":                  "TransitionDeploy",
	"deploys.failure_reason":                       "CloseBuildAwaitingDeploys TransitionDeploy",
	"deploys.pre_deploy_command":                   "SetDeployPreDeployRun",
	"deploys.queued_waits":                         "AddDeployQueuedWait",
	"deploys.rollback_runtime_note":                "SetDeployRollbackRuntime",
	"deploys.rollout_command":                      "SetDeployRollout",
	"deploys.stall_reason":                         "SetDeployStallReason",
	"deploys.trigger_user_agent":                   "CreateDeploy",
	"deploys.unpublished_files":                    "SetDeployUnpublished",
	"domains.verification_reason":                  "RecordDomainVerificationAttempt",
	"egress_attack_window_changes.actor":           "DeclareEgressAttackWindow",
	"egress_attack_window_changes.reason":          "DeclareEgressAttackWindow",
	"egress_attack_windows.actor":                  "DeclareEgressAttackWindow",
	"egress_attack_windows.reason":                 "DeclareEgressAttackWindow",
	"egress_attack_windows.withdraw_reason":        "WithdrawEgressAttackWindow",
	"egress_attack_windows.withdrawn_by":           "WithdrawEgressAttackWindow",
	"environments.ip_allow_list":                   "SetEnvironmentACL",
	"git_webhook_deliveries.last_error":            "RetryGitWebhookDelivery FailGitWebhookDelivery",
	"jobs.reason":                                  "ObserveJob",
	"membership_role_reconciliations.last_error":   "FailRoleReconciliation",
	"notification_slack_connections.channel_name":  "UpsertNotificationSlackConnection",
	"notification_slack_connections.team_name":     "UpsertNotificationSlackConnection",
	"sandbox_builds.failure_reason":                "FailSandboxBuild",
	"sandbox_builds.working_dir":                   "CreateSandboxBuild SetSandboxBuildWorkingDir",
	"sandbox_executions.command":                   "RecordSandboxExecution SetSandboxExecutionCommand",
	"sandbox_snapshots.error":                      "FailSandboxSnapshot",
	"service_event_facts.message":                  "InsertServiceEventFact TransitionDeploy",
	"usage_hourly.billing_export_error":            "RecordUsageExportResult",
	"usage_hourly.billing_export_error_code":       "RecordUsageExportResult",
	"webhook_deliveries.last_error":                "CompleteWebhookAttempt",
	"webhook_deliveries.response_body":             "CompleteWebhookAttempt",
	"webhook_delivery_attempts.response_body":      "CompleteWebhookAttempt",
	"webhook_delivery_attempts.transport_error":    "CompleteWebhookAttempt",
	"workspace_ip_allow_lists.ip_allow_list":       "SetWorkspaceIPAllowList",
}

// checkedText lists, by table, the columns whose text bex composes or refuses
// at the API boundary.
var checkedText = map[string]string{
	"agent_automations":                 "name paused_reason template triggers",
	"agent_environments":                "agent_data_use_acks custom_hosts",
	"agent_repo_environments":           "checks setup",
	"agent_secret_scopes":               "name",
	"agent_session_dispatches":          "wait_spec",
	"agent_session_queued_messages":     "prompt request",
	"agent_session_retained_images":     "release_reason",
	"agent_session_turns":               "attachments output_schema retention_reason skills",
	"agent_sessions":                    "applied_secrets pr_auto_merge secret_names tags title",
	"agent_skill_versions":              "content message",
	"agent_skills":                      "body description extra name triggers",
	"alert_email_streams":               "resource_name",
	"apps":                              "display_name name",
	"audit_events":                      "display_name_from display_name_to env_group_name env_var_keys environment_from environment_to maintenance_uri_from maintenance_uri_to project_from project_to secret_file_names target target_name",
	"billing_enforcements":              "resource_name",
	"blueprint_env_group_claims":        "name",
	"blueprint_resource_claims":         "full_name name",
	"blueprint_syncs":                   "required_manual_env_vars",
	"blueprints":                        "manifest name",
	"cli_telemetry_events":              "agent_signals ci_signals command",
	"datastore_event_facts":             "display_name",
	"deploys":                           "deferred_request registry_credential_name",
	"egress_hours":                      "answer",
	"env_groups":                        "env_keys file_names name service_links sync_holds",
	"environments":                      "name",
	"github_claim_selections":           "candidates",
	"github_deployments":                "environment",
	"jobs":                              "start_command",
	"object_access_keys":                "name",
	"object_buckets":                    "cors lifecycle name",
	"object_multipart_uploads":          "key",
	"organization_api_keys":             "label",
	"organizations":                     "name",
	"projects":                          "name",
	"push_notifications":                "alert_text body title",
	"registry_credentials":              "name username",
	"resource_display_names":            "display_name",
	"sandbox_group_credentials":         "injection_name injection_template paths",
	"sandbox_group_credential_versions": "config_json",
	"sandbox_groups":                    "name",
	"sandbox_names":                     "name",
	"sandbox_port_holds":                "reason",
	"sandbox_records":                   "shared_filesystems view",
	"sandbox_snapshots":                 "name network_policy",
	"saved_searches":                    "filters name",
	"service_disks":                     "mount_path name",
	"service_event_disk_usage":          "disk_name mount_path",
	"service_event_index":               "service_name",
	"shared_filesystems":                "name",
	"ssh_keys":                          "name",
	"tenants":                           "display_name name",
	"usage_retired_resources":           "display_name name",
	"webhook_deliveries":                "payload",
	"webhook_endpoints":                 "disabled_reason name",
	"workspace_creation_attempts":       "name",
}

// idColumns matches the names that are an id or one of a fixed set in every
// table. A name a diagnostic could have (error, reason, message, note, detail,
// output) never belongs here.
var idColumns = regexp.MustCompile(`^(id|subject|kind|status|state|phase|stage|region|tier|role|plan|trigger|source|repo|branch|slug|nonce|epoch|digest|` +
	`created_by|updated_by|invited_by|requested_by|canceled_by|triggered_by|` +
	`.*_(id|ids|subject|sha|hash|digest|type|key|kind|status|state))$`)

// idText lists, by table, the rest of the ids and fixed sets.
var idText = map[string]string{
	"account_deletions":                    "deleted_marker workspace_plan",
	"agent_automation_runs":                "outcome",
	"agent_automations":                    "notify_email overlap_policy",
	"agent_environments":                   "default_model default_template disabled_agents disabled_models enabled_providers known_models network_tier",
	"agent_model_threshold_charges":        "hosted_invoice_url",
	"agent_model_usage_events":             "cost_source model",
	"agent_repo_environment_build_rebases": "base_image",
	"agent_repo_environment_builds":        "base_image failure_code version",
	"agent_repo_environments":              "version",
	"agent_secret_scopes":                  "scope",
	"agent_session_attachments":            "direction sha256",
	"agent_session_feedback":               "actor author base_failing_ref url",
	"agent_session_queued_messages":        "author",
	"agent_session_retained_images":        "base_image",
	"agent_session_tool_outputs":           "field",
	"agent_session_turns":                  "delivery_mode retention retention_cause started_by",
	"agent_sessions":                       "delivery_mode editor_opened_by failure_cause failure_reason_code pr_url review_head_ref takeover_head_ref",
	"alert_email_streams":                  "event",
	"alert_email_watermarks":               "key name",
	"app_router_names":                     "router",
	"apps":                                 "build_source_image container_policy image object_name port_mode type",
	"audit_events":                         "auto_deploy_reason auto_deploy_trigger billing_status_from billing_status_to build_source_from build_source_to caller caller_method domain login_methods_from login_methods_to maxmemory_policy oauth_audience oauth_grant_scopes oauth_scopes outcome overlapping_deploy_policy persistence_mode plan_from plan_to relation repo_from repo_to resource role_from role_to service_event_actor source_ip suspender_actor verb",
	"avatar_uploads":                       "method oauth_audience oauth_scopes",
	"billing_agent_model_writeoffs":        "card_fingerprint",
	"billing_export_issues":                "actor event_name resolution",
	"billing_lifecycles":                   "recovery_target source_event_outcome",
	"billing_notifications":                "mailed_to",
	"billing_overdue_payments":             "outcome reason",
	"billing_provider_mappings":            "payment_method_rejection",
	"blueprint_auto_sync_intents":          "path",
	"blueprint_syncs":                      "auto_source_branch auto_source_path auto_source_repo failure_reason plan_branch plan_path plan_regions",
	"blueprints":                           "existing_resources path resource_suffix",
	"cli_telemetry_events":                 "arch bex_version cli_version os output_format",
	"datastore_event_facts":                "backup_name reason_code version_from version_to",
	"datastore_observed_checkpoints":       "availability current_primary last_backup_name last_backup_phase platform_suspender restore_outcome stale_replicas started_backup wal_archiving",
	"deploys":                              "app_restart_instances build_deploy_scope clone_lines commit image live_urls port_scan_found resolved_image rollback_of runtime updated_property",
	"device_push_subscriptions":            "language platform provider token",
	"domain_claim_history":                 "host",
	"domains":                              "challenge host redirect_for_name",
	"egress_attack_window_changes":         "action",
	"env_groups":                           "op_phase",
	"git_connections":                      "account_login",
	"git_webhook_deliveries":               "event key_class",
	"git_webhook_redeliveries":             "event guid owner ref",
	"git_webhook_replay_epoch_leases":      "key_class",
	"git_webhook_replay_retired_epochs":    "key_class",
	"git_webhook_replays":                  "key_class scope",
	"github_deployments":                   "environment_url gave_up log_url ref",
	"jobs":                                 "service_name",
	"log_stream_settings":                  "endpoint setting",
	"log_subscription_slots":               "workspace",
	"metrics_stream_code_totals":           "codes totals",
	"metrics_stream_settings":              "provider url",
	"notification_owner_policies":          "notifications_to_send",
	"notification_settings":                "push_policy",
	"object_access_keys":                   "created_sign_in permission",
	"object_multipart_parts":               "etag",
	"oidc_signing_keys":                    "kid",
	"organization_invites":                 "email",
	"organizations":                        "allowed_login_methods",
	"product_activity_events":              "outcome provenance surface",
	"product_analytics_audiences":          "audience",
	"push_deliveries":                      "last_error_code",
	"push_notifications":                   "deep_link urgency",
	"push_watermark":                       "key",
	"registry_credentials":                 "host registry",
	"sandbox_builds":                       "failure_code name source_image source_reference source_repository",
	"sandbox_executions":                   "operation type",
	"sandbox_group_credential_versions":    "fingerprint secret_ref",
	"sandbox_group_credentials":            "current_fingerprint current_secret_ref domain methods",
	"sandbox_lifecycle_events":             "user_email",
	"sandbox_records":                      "owner",
	"sandbox_running_intervals":            "pod_name",
	"sandbox_snapshots":                    "source_ref",
	"sandbox_storage_objects":              "ref",
	"saved_searches":                       "type",
	"service_event_checkpoints":            "availability service_phase",
	"service_event_facts":                  "branch_from branch_to commit_url image memory_limit reason_code",
	"ssh_keys":                             "created_sign_in fingerprint",
	"ssh_sessions":                         "remote_address result transport",
	"stripe_billing_events":                "outcome reason",
	"tenant_invites":                       "email",
	"tenant_members":                       "key_permissions",
	"tenants":                              "billing_email email overlapping_deploy_policy privacy",
	"usage_egress_identities":              "routers",
	"usage_hourly":                         "billing_export_event_name",
	"usage_late_writes":                    "new_tier old_tier",
	"usage_retired_resources":              "namespace",
	"user_theme_settings":                  "log_theme_setting theme_setting",
	"webhook_delivery_attempts":            "origin",
	"webhook_endpoints":                    "event_types secret url",
	"webhook_watermark":                    "key",
	"webpush_subscriptions":                "auth endpoint language p256dh",
	"workspace_create_leases":              "holder",
	"workspace_creation_attempts":          "billing_email",
}

// textColumns reads every column a string can fail to be stored in.
func textColumns(ctx context.Context, db schemaQuerier) ([]string, error) {
	return schemaColumns(ctx, db, `c.udt_name IN ('text', '_text', 'varchar', '_varchar', 'json', 'jsonb')`)
}

// checkTextColumns names every live column in no class or in two, and every
// listed column that is gone.
func checkTextColumns(live []string) error {
	classes := make(map[string]int)
	for column := range freeText {
		classes[column]++
	}
	for _, class := range []map[string]string{checkedText, idText} {
		for table, columns := range class {
			for _, column := range strings.Fields(columns) {
				classes[table+"."+column]++
			}
		}
	}
	var problems []string
	for _, column := range live {
		_, name, _ := strings.Cut(column, ".")
		listed := classes[column]
		delete(classes, column)
		switch {
		case listed > 1 || listed == 1 && idColumns.MatchString(name):
			problems = append(problems, column+" is in more than one class")
		case listed == 0 && !idColumns.MatchString(name):
			problems = append(problems, column+" is in no class: can it hold text bex neither wrote nor checked?")
		}
	}
	for _, column := range slices.Sorted(maps.Keys(classes)) {
		problems = append(problems, column+" is listed and gone")
	}
	if len(problems) == 0 {
		return nil
	}
	return errors.New(strings.Join(problems, "\n"))
}

func TestFreeTextColumnsAreClassified(t *testing.T) {
	st, ctx := newReplayTestStore(t), context.Background()
	live, err := textColumns(ctx, st.Pool)
	if err != nil {
		t.Fatal(err)
	}
	if err := checkTextColumns(live); err != nil {
		t.Fatalf("classify each column in freeText, checkedText or idText:\n%v", err)
	}

	// A migration that adds a column, or drops one, is what this must catch.
	tx, err := st.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `
		CREATE TABLE seeded_text (id text, note text, tags text[], extra jsonb, size bigint);
		ALTER TABLE jobs RENAME COLUMN reason TO outcome_text`); err != nil {
		t.Fatal(err)
	}
	if live, err = textColumns(ctx, tx); err != nil {
		t.Fatal(err)
	}
	got := fmt.Sprint(checkTextColumns(live))
	for _, want := range []string{
		"seeded_text.note is in no class", "seeded_text.tags is in no class", "seeded_text.extra is in no class",
		"jobs.outcome_text is in no class", "jobs.reason is listed and gone",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("a changed schema reported:\n%s\nwant %q", got, want)
		}
	}
	if strings.Contains(got, "seeded_text.id") || strings.Contains(got, "seeded_text.size") {
		t.Errorf("an id or a number was reported:\n%s", got)
	}
}
