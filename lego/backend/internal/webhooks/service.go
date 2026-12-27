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

// Package webhooks is the outbound event webhooks feature (w3/m11): a
// workspace registers a destination URL + an event-type subscription, and bex
// pushes signed, thin-payload notifications when those transitions happen —
// Render's /webhooks direction (Render → you), closing bex's inbound-only
// webhook asymmetry (docs/ADR018/platform-events-integrations.md).
//
// # One instrumentation pass (w3/m11/t002)
//
// bex does not add a webhook write path. The event SOURCE is the same
// three-source composition the per-service events feed derives from (deploys +
// audit_events + typed service_event_facts) — the Worker's dispatcher tails it
// workspace-wide through a durable watermark (store.ListWebhookEvents) instead
// of paging it per-service. The write paths were instrumented exactly once
// (deploy rows, audit targets, or a typed fact producer); a webhook therefore
// fires for a transition no matter which path performed it (an API verb, a
// git-push redeploy, the reconciler closing a deploy), and emission can never
// block or fail a verb — there IS no emission, only rows the verb already
// wrote.
//
// # Vocabulary
//
// Render's webhook event names (verified live, render.com/docs/webhooks
// 2026-07-18), scoped to transitions bex can record truthfully: deploy rows,
// audited API intent, and typed observed/Git facts. Unsupported provider
// maintenance, workflow and preview events have no durable bex source, so they
// are omitted, not faked.
//
// # Delivery semantics (w3/m11/t003, matching Render's documented behavior)
//
// Thin payload {type, timestamp, data: {id, serviceId, serviceName, status?}};
// Standard-Webhooks HMAC-SHA256 signing (webhook-id/-timestamp/-signature
// headers); 2xx within 15s or the attempt failed; up to 8 total attempts on a
// bounded exponential backoff (final ~33h out); a failure notice emailed
// after 3 consecutive failures; the endpoint auto-disabled (until manually
// re-enabled) once retries are exhausted.
//
// # Deliberate divergences from Render
//
//   - GraphQL and MCP management and the retry diagnostics are bex
//     extensions; Render publishes the REST family and the dashboard only.
//
// Requires the control-plane store (BEX_CP_DB_URI): endpoints, deliveries,
// and both event sources live there, so with it unwired every verb reports
// core.ErrWebhooksUnavailable (503) — omitted, not faked.
package webhooks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/eventvocab"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/types/netutil"
)

// Render's webhook event types (the subset bex can emit truthfully), spelled
// exactly as render.com/docs/webhooks spells them, except branch_changed, an
// explicit bex extension for the dashboard label Render exposes without an
// equivalent public enum. Intent suspender_* and observed service_* remain
// distinct in the service feed; outbound notifications use observed service_*.
const (
	TypeDeployStarted      = "deploy_started"
	TypeDeployEnded        = "deploy_ended"
	TypeBranchDeleted      = "branch_deleted"
	TypeBuildStarted       = "build_started"
	TypeBuildEnded         = "build_ended"
	TypePreDeployStarted   = "pre_deploy_started"
	TypePreDeployEnded     = "pre_deploy_ended"
	TypeJobRunEnded        = "job_run_ended"
	TypeAutoDeployEnabled  = "auto_deploy_enabled"
	TypeAutoDeployDisabled = "auto_deploy_disabled"
	TypeServerRestarted    = "server_restarted"
	TypeServiceSuspended   = "service_suspended"
	TypeServiceResumed     = "service_resumed"
	// Free-tier idle auto-sleep (w6/m47). Subscribers watching
	// service_suspended for an unexpected suspension must not be paged by every
	// routine sleep cycle, so auto-sleep is its own opt-in pair.
	TypeServiceHibernated = "service_hibernated"
	TypeServiceWoken      = "service_woken"
	// Project/environment reassignment (w6/m134) — a bex extension; the thin
	// payload stays value-free and a receiver hydrates the placement detail
	// via the shared evt-… id (GET /v1/events/{id}).
	TypeServiceMoved               = "service_moved"
	TypeInstanceCountChanged       = "instance_count_changed"
	TypeAutoscalingConfigChanged   = "autoscaling_config_changed"
	TypeCronJobRunStarted          = "cron_job_run_started"
	TypeCronJobRunEnded            = "cron_job_run_ended"
	TypeMaintenanceModeEnabled     = "maintenance_mode_enabled"
	TypeMaintenanceModeURIUpdated  = "maintenance_mode_uri_updated"
	TypePlanChanged                = eventvocab.TypePlanChanged
	TypePostgresCreated            = eventvocab.TypePostgresCreated
	TypePostgresRestarted          = eventvocab.TypePostgresRestarted
	TypePostgresCredentialsCreated = eventvocab.TypePostgresCredentialsCreated
	TypePostgresCredentialsDeleted = eventvocab.TypePostgresCredentialsDeleted
	TypePostgresBackupStarted      = eventvocab.TypePostgresBackupStarted
	// Field-level datastore configuration changes (w3/m82, w5/m138).
	TypePostgresHAStatusChanged               = eventvocab.TypePostgresHAStatusChanged
	TypePostgresConnectionPoolEnabledChanged  = eventvocab.TypePostgresConnectionPoolEnabledChanged
	TypePostgresDiskSizeChanged               = eventvocab.TypePostgresDiskSizeChanged
	TypePostgresReadReplicasChanged           = eventvocab.TypePostgresReadReplicasChanged
	TypePostgresDiskAutoscalingEnabledChanged = eventvocab.TypePostgresDiskAutoscalingEnabledChanged
	TypeKeyValueConfigRestart                 = eventvocab.TypeKeyValueConfigRestart
	// Observed datastore lifecycle (w3/m82). Unlike every datastore name above
	// these are not audit effects: the control-plane reconciler derives them
	// from Database/KeyValue status and records them as typed
	// datastore_event_facts rows, which is why they enter through factEvents.
	// Postgres says "unavailable" and Key Value "unhealthy" — Render's own
	// asymmetry, kept rather than normalized.
	TypePostgresUnavailable      = eventvocab.TypePostgresUnavailable
	TypePostgresAvailable        = eventvocab.TypePostgresAvailable
	TypeKeyValueUnhealthy        = eventvocab.TypeKeyValueUnhealthy
	TypeKeyValueAvailable        = eventvocab.TypeKeyValueAvailable
	TypePostgresBackupCompleted  = eventvocab.TypePostgresBackupCompleted
	TypePostgresBackupFailed     = eventvocab.TypePostgresBackupFailed
	TypePostgresRestoreSucceeded = eventvocab.TypePostgresRestoreSucceeded
	TypePostgresRestoreFailed    = eventvocab.TypePostgresRestoreFailed
	TypePostgresUpgradeStarted   = eventvocab.TypePostgresUpgradeStarted
	TypePostgresUpgradeSucceeded = eventvocab.TypePostgresUpgradeSucceeded
	TypePostgresUpgradeFailed    = eventvocab.TypePostgresUpgradeFailed
	// Point-in-time recovery (w5/m141): base backups are checkpoints, and an
	// archiving failure stops the recovery window advancing.
	TypePostgresPITRCheckpointStarted   = eventvocab.TypePostgresPITRCheckpointStarted
	TypePostgresPITRCheckpointCompleted = eventvocab.TypePostgresPITRCheckpointCompleted
	TypePostgresPITRCheckpointFailed    = eventvocab.TypePostgresPITRCheckpointFailed
	TypePostgresWALArchiveFailed        = eventvocab.TypePostgresWALArchiveFailed
	// The primary moved (w2/m171): a failover or the failover verb promoted
	// the standby. The thin payload names the database; the new primary is
	// leaderId on the hydrated event.
	TypePostgresClusterLeaderChanged = eventvocab.TypePostgresClusterLeaderChanged
	// A read replica stopped syncing with its primary (w4/m511): thin payload
	// names the database, and the hydrated event carries Render's empty details.
	TypePostgresReadReplicaStale = eventvocab.TypePostgresReadReplicaStale
	// Persistent-disk lifecycle (ADR082; w8/m34). Render's webhook enum spells
	// these disk_created/disk_updated/disk_deleted — the earlier bex-only
	// disk_attached/disk_detached filters are rewritten by migration 0106.
	TypeDiskCreated          = "disk_created"
	TypeDiskUpdated          = "disk_updated"
	TypeDiskDeleted          = "disk_deleted"
	TypeDiskSnapshotRestored = "disk_snapshot_restored"
	TypeImagePullFailed      = "image_pull_failed"
	// Build-source events (w4/m510, ADR097), Render's spellings.
	TypeArtifactSourceChanged = "artifact_source_changed"
	TypeArtifactFetchFailed   = "artifact_fetch_failed"
	TypeServerFailed          = "server_failed"
	// TypeServerHardwareFailure is server_failed for an instance lost with its
	// node (w5/m142).
	TypeServerHardwareFailure = "server_hardware_failure"
	TypeServerAvailable       = "server_available"
	TypeBranchChanged         = "branch_changed"
	TypeCommitIgnored         = "commit_ignored"
	TypeAutoscalingStarted    = "autoscaling_started"
	TypeAutoscalingEnded      = "autoscaling_ended"
	// Platform-initiated zero-downtime handovers triggered by drain-guard before
	// a node roll or Cluster Autoscaler scale-down (w4/m504).
	TypeZeroDowntimeRedeployStarted = "zero_downtime_redeploy_started"
	TypeZeroDowntimeRedeployEnded   = "zero_downtime_redeploy_ended"
	// Edge caching (w9/m345): apps.SetCacheProfile turning the cache on or off,
	// a plan change to or from Free doing so (apps.SetPlanEdgeCache, w9/088),
	// and apps.PurgeCache. Render's dashboard picker leaves the three out; its
	// API, and bex's, accept them.
	TypeEdgeCacheEnabled  = "edge_cache_enabled"
	TypeEdgeCacheDisabled = "edge_cache_disabled"
	TypeEdgeCachePurged   = "edge_cache_purged"
	// A deploy whose build the operator refused because the workspace is out
	// of pipeline minutes (w9/m345).
	TypePipelineMinutesExhausted = "pipeline_minutes_exhausted"
	// Cloud coding-agent turn outcomes (ADR094 D9; w21/m260) — bex extensions
	// with no Render twin. A session's turn ending succeeded or failed pushes
	// {id, state, outcome} so an orchestrator need not poll. TypeAgentSession-
	// NeedsInput is advertised for subscription but never emitted: cloud agent
	// sessions never pause for a person (.pm/DO_NOT_DO.md #APPROVAL-MODE).
	TypeAgentSessionTurnSucceeded = "agent_session_turn_succeeded"
	TypeAgentSessionTurnFailed    = "agent_session_turn_failed"
	TypeAgentSessionNeedsInput    = "agent_session_needs_input"
	// Render's pinned OpenAPI event-type enum values that bex does not emit
	// (docs/render-artifacts/webhooks-api.md, w4/709): accepted and preserved
	// in a webhook's eventFilter so Render Terraform/CLI/API configurations
	// apply without 400, but never advertised in EventTypes or emitted.
	TypeMaintenanceStarted            = "maintenance_started"
	TypeMaintenanceEnded              = "maintenance_ended"
	TypePostgresConnectionPoolChanged = "postgres_connection_pool_changed"
)

// agentTurnEvents maps the phase an agent session turn ended in (the
// agent_session_turn_events row) to its webhook event type.
var agentTurnEvents = map[string]string{
	"completed": TypeAgentSessionTurnSucceeded,
	"failed":    TypeAgentSessionTurnFailed,
}

// verbEvents maps an audited verb ("<package>.<Method>", the same key
// internal/events maps) to the webhook event type it produces — the SINGLE
// source of the audit-side vocabulary: the dispatcher pushes exactly these
// verbs down into the store query, so a verb absent here is not a webhook
// event. Deploy transitions come from deploys rows, not a verb (see
// eventTypeOf).
var verbEvents = func() map[string]string {
	types := eventvocab.DatastoreAuditTypes()
	types["apps.Restart"] = TypeServerRestarted
	// w4/379: the store-backed restart's audit verb is its own entry point.
	types["deploys.Restart"] = TypeServerRestarted
	types["apps.Scale"] = TypeInstanceCountChanged
	types["apps.SetAutoscaling"] = TypeAutoscalingConfigChanged
	types["apps.DeleteAutoscaling"] = TypeAutoscalingConfigChanged
	types["apps.AddDisk"] = TypeDiskCreated
	types["apps.UpdateDisk"] = TypeDiskUpdated
	types["apps.DeleteDisk"] = TypeDiskDeleted
	types["apps.RestoreDiskSnapshot"] = TypeDiskSnapshotRestored
	types[core.AuditVerbMaintenanceModeEnabled] = TypeMaintenanceModeEnabled
	types[core.AuditVerbMaintenanceModeURIUpdated] = TypeMaintenanceModeURIUpdated
	types[core.AuditVerbSetPlan] = TypePlanChanged
	types[core.AuditVerbProjectServiceMoved] = TypeServiceMoved
	types[core.AuditVerbEnvironmentServiceMoved] = TypeServiceMoved
	types[core.AuditVerbPurgeCache] = TypeEdgeCachePurged
	types[core.AuditVerbLinkBuildSource] = TypeArtifactSourceChanged
	return types
}()

// legacyEventTypeAliases rewrites pre-w8/m34 subscription filter spellings to
// Render's names at Create/Update time. Migration 0106 rewrites stored rows;
// this keeps a client that still posts the old names from getting a 400.
var legacyEventTypeAliases = map[string]string{
	"disk_attached": "disk_created",
	"disk_detached": "disk_deleted",
}

// AcceptedEventTypes is every spelling a subscription filter may name: the
// emitted vocabulary, Render's pinned enum values bex does not emit (w4/709),
// plus the legacy aliases normalizeEventTypes rewrites. REST's request
// validator widens Render's pinned event enum with it, so the bex extensions
// (agent session turns) subscribe on REST as on GraphQL and MCP.
func AcceptedEventTypes() []string {
	return append(slices.Clone(subscribableEventTypes), slices.Sorted(maps.Keys(legacyEventTypeAliases))...)
}

// autoDeployVerb and the edge-cache toggle verbs (core.EdgeCacheToggleVerbs)
// each produce two event types, told apart by the toggle their audit rows
// record (project), so none is in verbEvents.
const autoDeployVerb = core.AuditVerbSetAutoDeploy

var factEvents = map[string]string{
	string(store.EventFactImagePullFailed):             TypeImagePullFailed,
	string(store.EventFactArtifactFetchFailed):         TypeArtifactFetchFailed,
	string(store.EventFactServiceSuspended):            TypeServiceSuspended,
	string(store.EventFactServiceResumed):              TypeServiceResumed,
	string(store.EventFactServiceHibernated):           TypeServiceHibernated,
	string(store.EventFactServiceWoken):                TypeServiceWoken,
	string(store.EventFactServerFailed):                TypeServerFailed,
	string(store.EventFactServerHardwareFailure):       TypeServerHardwareFailure,
	string(store.EventFactServerAvailable):             TypeServerAvailable,
	string(store.EventFactBranchChanged):               TypeBranchChanged,
	string(store.EventFactCommitIgnored):               TypeCommitIgnored,
	string(store.EventFactAutoscalingStarted):          TypeAutoscalingStarted,
	string(store.EventFactAutoscalingEnded):            TypeAutoscalingEnded,
	string(store.EventFactZeroDowntimeRedeployStarted): TypeZeroDowntimeRedeployStarted,
	string(store.EventFactZeroDowntimeRedeployEnded):   TypeZeroDowntimeRedeployEnded,
	string(store.EventFactBranchDeleted):               TypeBranchDeleted,
	string(store.EventFactBuildStarted):                TypeBuildStarted,
	string(store.EventFactBuildEnded):                  TypeBuildEnded,
	string(store.EventFactPreDeployStarted):            TypePreDeployStarted,
	string(store.EventFactPreDeployEnded):              TypePreDeployEnded,
	string(store.EventFactJobRunEnded):                 TypeJobRunEnded,
	string(store.EventFactCronRunStarted):              TypeCronJobRunStarted,
	string(store.EventFactCronRunEnded):                TypeCronJobRunEnded,
	string(store.EventFactPipelineMinutesExhausted):    TypePipelineMinutesExhausted,

	// Managed-datastore facts (w3/m82). They live in datastore_event_facts
	// rather than service_event_facts, but the composed feed the dispatcher
	// tails UNIONs both under EventSourceFact, so one fact_type → type map
	// serves them all.
	string(store.DatastoreFactPostgresUnavailable):             TypePostgresUnavailable,
	string(store.DatastoreFactPostgresAvailable):               TypePostgresAvailable,
	string(store.DatastoreFactKeyValueUnhealthy):               TypeKeyValueUnhealthy,
	string(store.DatastoreFactKeyValueAvailable):               TypeKeyValueAvailable,
	string(store.DatastoreFactPostgresBackupCompleted):         TypePostgresBackupCompleted,
	string(store.DatastoreFactPostgresBackupFailed):            TypePostgresBackupFailed,
	string(store.DatastoreFactPostgresRestoreSucceeded):        TypePostgresRestoreSucceeded,
	string(store.DatastoreFactPostgresRestoreFailed):           TypePostgresRestoreFailed,
	string(store.DatastoreFactPostgresUpgradeStarted):          TypePostgresUpgradeStarted,
	string(store.DatastoreFactPostgresUpgradeSucceeded):        TypePostgresUpgradeSucceeded,
	string(store.DatastoreFactPostgresUpgradeFailed):           TypePostgresUpgradeFailed,
	string(store.DatastoreFactPostgresPITRCheckpointStarted):   TypePostgresPITRCheckpointStarted,
	string(store.DatastoreFactPostgresPITRCheckpointCompleted): TypePostgresPITRCheckpointCompleted,
	string(store.DatastoreFactPostgresPITRCheckpointFailed):    TypePostgresPITRCheckpointFailed,
	string(store.DatastoreFactPostgresWALArchiveFailed):        TypePostgresWALArchiveFailed,
	string(store.DatastoreFactPostgresClusterLeaderChanged):    TypePostgresClusterLeaderChanged,
	string(store.DatastoreFactPostgresReadReplicaStale):        TypePostgresReadReplicaStale,
}

// auditVerbs is verbEvents' key set — the dispatcher's push-down filter,
// computed once.
var auditVerbs = func() []string {
	verbs := slices.Collect(maps.Keys(verbEvents))
	verbs = append(verbs, autoDeployVerb)
	verbs = append(verbs, core.EdgeCacheToggleVerbs...)
	slices.Sort(verbs)
	return verbs
}()

// EventTypes is the full advertised (emitted) vocabulary, sorted — what
// GET /v1/webhooks/event-types, GraphQL webhookEventTypes, and MCP
// list_webhook_endpoints serve. The dashboard's picker lists it minus the
// edge-cache types, which Render's picker leaves to its API (w9/m345).
var EventTypes = func() []string {
	set := map[string]bool{TypeDeployStarted: true, TypeDeployEnded: true}
	set[TypeAutoDeployEnabled] = true
	set[TypeAutoDeployDisabled] = true
	set[TypeEdgeCacheEnabled] = true
	set[TypeEdgeCacheDisabled] = true
	for _, t := range verbEvents {
		set[t] = true
	}
	for _, t := range factEvents {
		set[t] = true
	}
	for _, t := range agentTurnEvents {
		set[t] = true
	}
	set[TypeAgentSessionNeedsInput] = true
	return slices.Sorted(maps.Keys(set))
}()

// renderUnemittedEventTypes are the values in Render's pinned OpenAPI event
// enum that bex does not emit (w4/709). They are accepted in eventFilter so
// Render configurations apply cleanly, without entering the advertised
// EventTypes vocabulary.
var renderUnemittedEventTypes = []string{
	"workflow_version_ended",
	TypeMaintenanceEnded,
	TypeMaintenanceStarted,
	TypePostgresConnectionPoolChanged,
}

// subscribableEventTypes is every canonical event type a webhook's eventFilter
// may store, in canonical sorted order: the emitted EventTypes plus
// renderUnemittedEventTypes (w4/709).
var subscribableEventTypes = func() []string {
	set := make(map[string]bool, len(EventTypes)+len(renderUnemittedEventTypes))
	for _, t := range EventTypes {
		set[t] = true
	}
	for _, t := range renderUnemittedEventTypes {
		set[t] = true
	}
	return slices.Sorted(maps.Keys(set))
}()

// EndpointStore is the Service's seam to the control-plane store —
// *store.PGStore satisfies it; a fake backs the tests. nil => the store is
// off (BEX_CP_DB_URI unset).
type EndpointStore interface {
	CreateWebhookEndpoint(ctx context.Context, tenantID, name, url, secret string, eventTypes []string, enabled bool, createdBy string, limit int) (store.WebhookEndpoint, error)
	ListWebhookEndpoints(ctx context.Context, tenantIDs []string, afterAt time.Time, afterKey string, limit int) ([]store.WebhookEndpoint, error)
	GetWebhookEndpoint(ctx context.Context, tenantID, id string) (store.WebhookEndpoint, error)
	WebhookEndpointWorkspace(ctx context.Context, id string) (string, error)
	SetWebhookEndpointEnabled(ctx context.Context, tenantID, id string, enabled bool, reason string) (store.WebhookEndpoint, error)
	UpdateWebhookEndpoint(ctx context.Context, tenantID, id string, patch store.WebhookEndpointPatch) (store.WebhookEndpoint, error)
	DeleteWebhookEndpoint(ctx context.Context, tenantID, id string) error
	ListWebhookAttempts(ctx context.Context, filter store.WebhookAttemptFilter) ([]store.WebhookAttempt, error)
	QueueWebhookResend(ctx context.Context, request store.WebhookResendRequest) (store.WebhookAttempt, error)
}

// Service is the webhook-endpoint management feature: CRUD + delivery
// history, one implementation behind the three surfaces. The delivery Worker
// is a separate type (worker.go) — it acts for the platform, not a caller,
// so it carries no verbs and no authorization.
type Service struct {
	*core.Base
	Store   EndpointStore
	Metrics *Metrics
	// UserIDs names an endpoint's creator by usr- id (w9/m1017).
	UserIDs core.UserIDLookup
	// checkHost decides whether a destination host may be saved; nil is
	// publicHost with the system resolver. Only this package's tests set it,
	// to answer DNS themselves or to admit their loopback receivers.
	checkHost func(ctx context.Context, host string) error
}

// nameCreators shows each endpoint's creator as the person's usr- id, in
// place: an endpoint an API key made names that key's creator, and one that
// names no person reads empty, never a client UUID.
func (s *Service) nameCreators(ctx context.Context, views []EndpointView) error {
	subjects := make([]string, 0, len(views))
	for _, v := range views {
		if v.CreatedBy != "" {
			subjects = append(subjects, v.CreatedBy)
		}
	}
	if len(subjects) == 0 {
		return nil
	}
	named, err := core.PersonUserIDs(ctx, s.KeyCreators, s.UserIDs, subjects)
	if err != nil {
		return err
	}
	for i := range views {
		views[i].CreatedBy = named[views[i].CreatedBy]
	}
	return nil
}

// named is nameCreators for one view.
func (s *Service) named(ctx context.Context, v EndpointView) (EndpointView, error) {
	views := []EndpointView{v}
	err := s.nameCreators(ctx, views)
	return views[0], err
}

// EndpointView is the neutral shape every adapter renders. Secret is
// populated for a caller who may manage the workspace's webhooks and empty
// for anyone else (toView).
type EndpointView struct {
	ID                 string
	Name               string
	URL                string
	OwnerID            string
	EventTypes         []string
	Enabled            bool
	DisabledReason     string
	Secret             string
	CreatedBy          string
	CreatedAt          string
	UpdatedAt          string
	Cursor             string
	LatestStatus       string
	LatestSentAt       string
	LatestParentStatus string
}

// Delivery statuses a DeliveryView reports. Each value describes one immutable
// attempt; ParentStatus separately describes the logical notification and its
// remaining retry schedule.
const (
	DeliveryPending   = store.WebhookAttemptPending
	DeliveryDelivered = store.WebhookAttemptDelivered
	DeliveryFailed    = store.WebhookAttemptFailed
)

// DeliveryView is one send attempt or a just-queued manual reservation. The
// request/response evidence is bounded by the store and never carries the
// endpoint signing secret. Cursor pages completed attempts on immutable
// (sentAt,id); a pending Resend response has no cursor until the worker sends
// it, and history omits it until then.
type DeliveryView struct {
	ID        string `json:"id"`
	EventID   string `json:"eventId"`
	EventType string `json:"eventType"`
	ServiceID string `json:"serviceId"`
	// ServiceName is the subject's display name as it was RECORDED in this
	// attempt's own delivered payload (worker.go's payloadData.ServiceName) —
	// never a live lookup. That is what makes it survive a rename or a delete:
	// the row states what bex told the receiver at send time. "" whenever the
	// stored body is absent, unparseable, or predates the field.
	ServiceName    string `json:"serviceName"`
	Status         string `json:"status"`
	AttemptNumber  int    `json:"attemptNumber"`
	StatusCode     int    `json:"statusCode"`
	TransportError string `json:"transportError"`
	ResponseBody   string `json:"responseBody"`
	RequestBody    string `json:"requestBody"`
	SentAt         string `json:"sentAt"`
	NextAttemptAt  string `json:"nextAttemptAt"`
	ParentStatus   string `json:"parentStatus"`
	Cursor         string `json:"cursor"`
}

// workspaceID is the store key for the caller's endpoints: the caller's
// tenant when resolvable, else the single-workspace default (mirrors
// registrycreds.Service.workspaceID).
// toView projects a stored endpoint for a caller. manager is true for Create
// (whose caller passed the credential-class gate) and for any caller passing
// the reveal predicate (can_manage plus the credential class, grant, and
// fresh authority — mayManageWorkspace, which Get/List/Update/SetEnabled all
// share). They see the exact destination and the signing secret, as Render
// returns `secret` on create, list, get and patch (w3/m282). The destination
// URL carries the integration capability and the secret forges deliveries, so
// every other caller gets the redacted origin (round-13 #7) and no secret —
// including a delegated caller whose rename/disable the verbs permit but
// whose repoint the class gate refuses. The secret adds nothing a manager
// lacks: a manager may already repoint the destination.
func toView(e store.WebhookEndpoint, manager bool) EndpointView {
	v := EndpointView{
		ID:                 e.ID,
		Name:               e.Name,
		URL:                e.URL,
		OwnerID:            e.TenantID,
		EventTypes:         e.EventTypes,
		Enabled:            e.Enabled,
		DisabledReason:     e.DisabledReason,
		CreatedBy:          e.CreatedBy,
		CreatedAt:          e.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:          e.UpdatedAt.UTC().Format(time.RFC3339),
		Cursor:             core.EncodeKeysetCursor(e.CreatedAt, e.ID),
		LatestStatus:       e.LatestAttemptStatus,
		LatestParentStatus: e.LatestParentStatus,
	}
	if e.LatestAttemptAt != nil {
		v.LatestSentAt = e.LatestAttemptAt.UTC().Format(time.RFC3339)
	}
	if manager {
		v.Secret = e.Secret
	} else {
		v.URL = RedactedURL(e.URL)
	}
	return v
}

// toDeliveryView projects a stored attempt for a member read. destURL is the
// endpoint's stored destination (round-14 #4): rows persisted before transport
// errors were sanitized at the write seam may embed the exact capability URL
// in transport_error, so any literal occurrence is collapsed to the same redacted
// origin non-admin endpoint reads show. New rows never carry it in the first
// place — the worker sanitizes before persisting — so this is a migration-time
// scrub, not a live leak.
func toDeliveryView(d store.WebhookAttempt, destURL string) DeliveryView {
	v := DeliveryView{
		ID:             d.ID,
		EventID:        d.EventID,
		EventType:      d.EventType,
		ServiceID:      d.ServiceID,
		ServiceName:    recordedServiceName(d.Payload),
		Status:         d.Status,
		AttemptNumber:  d.AttemptNumber,
		StatusCode:     d.StatusCode,
		TransportError: scrubDeliveryEvidence(d.TransportError, destURL),
		ResponseBody:   d.ResponseBody,
		RequestBody:    d.Payload,
		ParentStatus:   d.ParentStatus,
	}
	if d.SentAt != nil {
		v.SentAt = d.SentAt.UTC().Format(time.RFC3339)
		v.Cursor = core.EncodeKeysetCursor(*d.SentAt, d.ID)
	}
	if d.NextAttemptAt != nil {
		v.NextAttemptAt = d.NextAttemptAt.UTC().Format(time.RFC3339)
	}
	return v
}

// recordedServiceName reads data.serviceName back out of one attempt's stored
// request body, so every surface (REST history, GraphQL, the Resend response)
// reports the same recorded name instead of each client re-parsing the blob.
//
// It is deliberately total: a delivery read must never fail because of what is
// in — or missing from — an old, truncated, or hand-written payload. An absent
// body, a non-JSON body, a JSON body that is not an object, a payload from
// before the field existed, and a wrongly typed data/serviceName all resolve to
// "" rather than an error. Whitespace is trimmed so a blank recorded name is
// indistinguishable from none.
func recordedServiceName(body string) string {
	if body == "" {
		return ""
	}
	var recorded struct {
		Data struct {
			ServiceName string `json:"serviceName"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(body), &recorded); err != nil {
		return ""
	}
	return strings.TrimSpace(recorded.Data.ServiceName)
}

// CreateRequest is Create's input. Name and URL are required. An empty
// EventTypes slice is Render's all-events subscription. OwnerID is the workspace to
// create in — Render's `ownerId` (empty means the caller's own resolved
// default workspace).
type CreateRequest struct {
	OwnerID    string
	Name       string
	URL        string
	EventTypes []string
	Enabled    bool
}

// authorizeWebhookCreate is Create's head for adapters that must judge
// surface-required fields (the REST create's enabled, ownerId and eventFilter
// presence): it authorizes before the adapter judges any of them, so an
// unauthorized caller reads the authz refusal, never a 400 naming which field
// was wrong — the log-stream-write half of the authorize-before-validate
// contract. The deferred audit keeps an allowed head silent (Create records
// the one row once the endpoint lands) while a denial is written at once
// under the same verb Create records, so every path audits as
// webhooks.Create. The checks run in Create's own order.
func (s *Service) authorizeWebhookCreate(ctx context.Context, ownerID string) (context.Context, error) {
	ctx = core.WithWorkspace(ctx, ownerID)
	if err := s.AuthorizeAs(core.WithDeferredAllowedWriteAudit(ctx), "webhooks.Create", core.RelCanManage); err != nil {
		return ctx, err
	}
	if err := s.AuthorizeExportClass(ctx); err != nil {
		return ctx, err
	}
	return ctx, nil
}

// authorizeWebhookUpdate is Update's head for adapters that must judge a raw
// field before calling it (the REST PATCH's eventFilter shape): it scopes
// and authorizes before the adapter judges anything, so an unauthorized
// caller reads the authz refusal, never the field's 400. The credential-class
// gate stays inside Update, which judges it per URL after validation — a
// delegated caller renaming an endpoint passes this head and is still refused
// only when it repoints. The deferred audit keeps an allowed head silent
// (Update's held check records the row) while a denial is written at once
// under the same verb Update records, so every path audits as
// webhooks.Update.
func (s *Service) authorizeWebhookUpdate(ctx context.Context, ownerID, id string) (context.Context, error) {
	ctx, err := s.scopeEndpoint(ctx, ownerID, id)
	if err != nil {
		return ctx, err
	}
	if err := s.AuthorizeTargetAs(core.WithDeferredAllowedWriteAudit(ctx), "webhooks.Update", core.RelCanManage, core.WebhookTarget(id)); err != nil {
		return ctx, err
	}
	return ctx, nil
}

// Create registers a new endpoint and returns it WITH its freshly minted
// signing secret, which later manager reads return too (w3/m282). Admin-only
// (RelCanManage) plus AuthorizeExportClass: an endpoint exports the workspace's
// whole activity stream to an external URL under a durable signing secret, so
// a delegated OAuth bex.write token cannot create one (w4/079). Sessions,
// platform clients and a bex API key a person minted pass (w9/m481: Render's
// keys "Create, update, and delete webhooks"); the key acts with its creator's
// role, so only an Admin's key gets past RelCanManage.
func (s *Service) Create(ctx context.Context, req CreateRequest) (EndpointView, error) {
	ctx = core.WithWorkspace(ctx, req.OwnerID)
	// The one CreateWebhookEvent is written once the endpoint exists, naming
	// it; a create refused by the plan or validation records none (w4/m321).
	if err := s.Authorize(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanManage); err != nil {
		return EndpointView{}, err
	}
	// Durable signing secret: a delegated (OAuth) bex.write token cannot
	// create webhook endpoints (w4/079). Sessions, platform clients and an
	// attributed bex API key pass (w9/m481).
	if err := s.AuthorizeExportClass(ctx); err != nil {
		return EndpointView{}, err
	}
	if s.Store == nil {
		return EndpointView{}, core.ErrWebhooksUnavailable
	}
	// Validation first: the name, URL and event types are pure functions of
	// the request, so an invalid create refuses on its own merits before the
	// plan gate a valid create meets below — on Hobby the caller reads which
	// field was wrong, never the plan refusal in its place. The destination
	// host, which may need a DNS lookup, is judged after the pure checks.
	name, err := normalizeName(req.Name)
	if err != nil {
		return EndpointView{}, err
	}
	dest, host, err := parseDestination(req.URL)
	if err != nil {
		return EndpointView{}, err
	}
	types, err := normalizeEventTypes(req.EventTypes)
	if err != nil {
		return EndpointView{}, err
	}
	if err := s.destinationHost(ctx, host); err != nil {
		return EndpointView{}, err
	}
	workspaceID := s.WorkspaceOrDefault(ctx)
	plan, hasPlan, err := s.WorkspacePlanOf(ctx, workspaceID)
	if err != nil {
		return EndpointView{}, err
	}
	// Paid plans compete for the last slot under the store's workspace lock,
	// even when no endpoints exist yet, so the limit is judged before the
	// write below.
	limit := store.MaxWebhookEndpointsPerWorkspace
	if hasPlan {
		if !core.PlanAllows(plan, core.FeatureWebhooks) {
			return EndpointView{}, core.NewBadRequestError(PlanLimitCode, core.PlanFeatureMessage(plan, core.FeatureWebhooks), map[string]any{"plan": plan})
		}
		limit = core.WebhookDestinationLimit(plan)
	}
	secret, err := NewSecret()
	if err != nil {
		return EndpointView{}, fmt.Errorf("mint webhook secret: %w", err)
	}
	createdBy, err := s.actorSubject(ctx)
	if err != nil {
		return EndpointView{}, err
	}
	e, err := s.Store.CreateWebhookEndpoint(ctx, workspaceID, name, dest, secret, types, req.Enabled, createdBy, limit)
	if err != nil {
		return EndpointView{}, mapCreateErr(err, plan, limit)
	}
	v := toView(e, true)
	s.RecordAllowedWrite(ctx, "webhooks.Create", core.RelCanManage, workspaceID, core.WebhookTarget(v.ID), v.Name)
	return s.named(ctx, v) // Create is admin-gated: echo the exact destination
}

// actorSubject resolves the subject stored for a webhook write
// (webhook_endpoints.created_by and webhook_delivery_attempts.requested_by).
// For an attributed bex API key it resolves the key's human creator via
// s.KeyCreator(ctx) — failing closed on key-registry lookup errors instead of
// persisting a raw Hydra OAuth2 client UUID (w34-routine/095) — so failure and
// auto-disable notices pass SubjectIsWorkspaceAdmin (kind='user'), resolve
// email via Kratos, survive API-key revocation while the human remains an
// admin, stop when the human is demoted or removed (round-14 #6), and
// anonymize on CleanupAccountSubject. Audit rows still record the calling key
// identity from ctx.
func (s *Service) actorSubject(ctx context.Context) (string, error) {
	id, ok := core.IdentityFrom(ctx)
	if !ok || id.Subject == "" {
		return "", nil
	}
	if id.IsAPIKey() && s.Base != nil {
		creator, isKey, err := s.KeyCreator(ctx)
		if err != nil {
			return "", err
		}
		if isKey && creator != "" {
			return creator, nil
		}
	}
	return id.Subject, nil
}

// PlanLimitCode is the refusal for a webhook the workspace plan does not allow
// (w8/m138), on REST, GraphQL and MCP alike.
const PlanLimitCode = "WEBHOOK_PLAN_LIMIT"

// EndpointLimitCode is the machine-readable refusal a caller sees when the
// workspace is already at the endpoint cap (w1/m67 F2). Named so REST, GraphQL,
// and MCP all surface the same code and the dashboard can render a human
// message instead of a raw store error.
const EndpointLimitCode = "WEBHOOK_ENDPOINT_LIMIT"

const (
	WebhookNameInvalidCode        = "WEBHOOK_NAME_INVALID"
	WebhookNameConflictCode       = "WEBHOOK_NAME_CONFLICT"
	WebhookURLInvalidCode         = "WEBHOOK_URL_INVALID"
	WebhookEventFilterInvalidCode = "WEBHOOK_EVENT_FILTER_INVALID"
)

// mapCreateErr turns the store's typed quota refusal into a coded API error.
// Every other store error passes through the shared mapping.
func mapCreateErr(err error, plan string, limit int) error {
	if errors.Is(err, store.ErrWebhookEndpointLimit) {
		if plan != "" && limit <= store.MaxWebhookEndpointsPerWorkspace {
			return core.NewBadRequestError(PlanLimitCode,
				fmt.Sprintf("the %s plan allows %d webhook destination(s); delete one or upgrade the plan before adding another", plan, limit),
				map[string]any{"plan": plan, "limit": limit})
		}
		return core.NewBadRequestError(EndpointLimitCode,
			fmt.Sprintf("this workspace already has the maximum of %d webhook endpoints; delete one before adding another",
				store.MaxWebhookEndpointsPerWorkspace),
			map[string]any{"limit": store.MaxWebhookEndpointsPerWorkspace})
	}
	return mapEndpointWriteErr(err)
}

func mapEndpointWriteErr(err error) error {
	if errors.Is(err, store.ErrConflict) {
		return core.NewConflictError(WebhookNameConflictCode,
			"a webhook with this name already exists in the workspace", nil)
	}
	return mapStoreErr(err)
}

// List returns the workspace's endpoints (secrets only for managers). ownerID
// optionally names the workspace (Render's `ownerId` filter); empty means the
// caller's own resolved default. Member read.
func (s *Service) List(ctx context.Context, ownerID string) ([]EndpointView, error) {
	return s.ListPage(ctx, []string{ownerID}, "", core.MaxPageLimit)
}

// ListPage returns a stable Render page across one or more authorized
// workspaces. ownerIDs are repeated ownerId query values; absent means the
// caller's resolved default workspace.
func (s *Service) ListPage(ctx context.Context, ownerIDs []string, cursor string, limit int) ([]EndpointView, error) {
	tenantIDs, err := s.authorizeListOwners(ctx, ownerIDs)
	if err != nil {
		return nil, err
	}
	return s.listTenantsPage(ctx, tenantIDs, cursor, limit)
}

// authorizeListOwners authorizes each workspace a list names, and returns
// them sorted, the caller's default standing for an absent one. Its audit
// verb is ListPage's on every surface, GraphQL's included, which judges its
// limit between the two halves.
func (s *Service) authorizeListOwners(ctx context.Context, ownerIDs []string) ([]string, error) {
	if len(ownerIDs) == 0 {
		ownerIDs = []string{""}
	}
	ownerSet := make(map[string]bool, len(ownerIDs))
	normalizedOwners := make([]string, 0, len(ownerIDs))
	// An owner id is taken as sent: Render's list does not trim one, and
	// looks ` tea-…` up as a workspace of its own (read live 2026-12-25,
	// w6/414).
	for _, ownerID := range ownerIDs {
		if ownerSet[ownerID] {
			continue
		}
		ownerSet[ownerID] = true
		normalizedOwners = append(normalizedOwners, ownerID)
	}
	tenantSet := make(map[string]bool, len(normalizedOwners))
	for _, ownerID := range normalizedOwners {
		if err := s.authorizeListOwner(ctx, ownerID); err != nil {
			return nil, err
		}
		tenantID := ownerID
		if tenantID == "" {
			tenantID = s.WorkspaceOrDefault(core.WithWorkspace(ctx, ownerID))
		}
		tenantSet[tenantID] = true
	}
	// The distinct-owner cap is judged only once every named workspace is
	// authorized: an unauthorized caller naming too many owners reads the
	// authz refusal, never the cap's 400.
	if len(normalizedOwners) > core.MaxPageLimit {
		return nil, core.NewBadRequestError("WEBHOOK_OWNER_FILTER_LIMIT",
			fmt.Sprintf("ownerId accepts at most %d distinct values", core.MaxPageLimit),
			map[string]any{"limit": core.MaxPageLimit})
	}
	return slices.Sorted(maps.Keys(tenantSet)), nil
}

// authorizeListOwner authorizes the list's can_view in one workspace, "" the
// caller's default, under ListPage's audit verb.
func (s *Service) authorizeListOwner(ctx context.Context, ownerID string) error {
	return s.AuthorizeAs(core.WithWorkspace(ctx, ownerID), "webhooks.ListPage", core.RelCanView)
}

// listTenantsPage is one page of the endpoints of the workspaces
// authorizeListOwners returned.
func (s *Service) listTenantsPage(ctx context.Context, tenantIDs []string, cursor string, limit int) ([]EndpointView, error) {
	if s.Store == nil {
		return nil, core.ErrWebhooksUnavailable
	}
	after, err := core.DecodeKeysetCursor(cursor)
	if err != nil {
		return nil, err
	}
	rows, err := s.Store.ListWebhookEndpoints(ctx, tenantIDs, after.At, after.Key, limit)
	if err != nil {
		return nil, err
	}
	// Resolve the exact-URL privilege per tenant once (a page can span several
	// authorized workspaces): only can_manage callers see the full destination.
	exact := make(map[string]bool, len(tenantIDs))
	for _, tenantID := range tenantIDs {
		exact[tenantID] = s.mayManageWorkspace(ctx, tenantID)
	}
	out := make([]EndpointView, 0, len(rows))
	for _, e := range rows {
		out = append(out, toView(e, exact[e.TenantID]))
	}
	if err := s.nameCreators(ctx, out); err != nil {
		return nil, err
	}
	return out, nil
}

// scopeEndpoint resolves the workspace a by-id endpoint verb acts in: the
// named one, else the endpoint's own (w4/m172). A caller outside it gets the
// verb's own 403 (ADR072's by-id matrix).
func (s *Service) scopeEndpoint(ctx context.Context, ownerID, id string) (context.Context, error) {
	var owner core.ResourceOwner
	if s.Store != nil {
		owner = func(ctx context.Context) ([]string, error) {
			return store.OwnerWorkspaces(s.Store.WebhookEndpointWorkspace(ctx, id))
		}
	}
	return s.ScopeByID(ctx, ownerID, owner)
}

// Get returns one endpoint. ownerID optionally names
// the workspace to look in; empty means the endpoint's own (scopeEndpoint).
// The store lookup is scoped to the acting workspace, so a named workspace
// without the endpoint reads 404, and one the caller is outside 403 (ADR072's
// by-id matrix). Member read.
func (s *Service) Get(ctx context.Context, ownerID, id string) (EndpointView, error) {
	ctx, err := s.scopeEndpoint(ctx, ownerID, id)
	if err != nil {
		return EndpointView{}, err
	}
	if err := s.Authorize(ctx, core.RelCanView); err != nil {
		return EndpointView{}, err
	}
	if s.Store == nil {
		return EndpointView{}, core.ErrWebhooksUnavailable
	}
	e, err := s.Store.GetWebhookEndpoint(ctx, s.WorkspaceOrDefault(ctx), id)
	if err != nil {
		return EndpointView{}, mapStoreErr(err)
	}
	return s.named(ctx, toView(e, s.mayManageWorkspace(ctx, e.TenantID)))
}

// SetEnabled flips an endpoint on or off — also how an auto-disabled endpoint
// is re-armed after its destination is fixed (Render: disabled "until you
// re-enable it"). Admin-only, matching Create.
func (s *Service) SetEnabled(ctx context.Context, ownerID, id string, enabled bool) (EndpointView, error) {
	ctx, err := s.scopeEndpoint(ctx, ownerID, id)
	if err != nil {
		return EndpointView{}, err
	}
	if err := s.Authorize(ctx, core.RelCanManage); err != nil {
		return EndpointView{}, err
	}
	if s.Store == nil {
		return EndpointView{}, core.ErrWebhooksUnavailable
	}
	e, err := s.Store.SetWebhookEndpointEnabled(ctx, s.WorkspaceOrDefault(ctx), id, enabled, "disabled manually")
	if err != nil {
		return EndpointView{}, mapStoreErr(err)
	}
	// The echo agrees with Get/List: only a caller passing the reveal
	// predicate sees the exact destination and the signing secret, so a
	// disable round-trip by a delegated caller cannot disclose the durable
	// secret the read verbs withhold.
	return s.named(ctx, toView(e, s.mayManageWorkspace(ctx, e.TenantID)))
}

// Delete removes an endpoint and (by cascade) its delivery history.
// Admin-only, matching Create.
func (s *Service) Delete(ctx context.Context, ownerID, id string) error {
	ctx, err := s.scopeEndpoint(ctx, ownerID, id)
	if err != nil {
		return err
	}
	if err := s.AuthorizeTarget(ctx, core.RelCanManage, core.WebhookTarget(id)); err != nil {
		return err
	}
	if s.Store == nil {
		return core.ErrWebhooksUnavailable
	}
	return mapStoreErr(s.Store.DeleteWebhookEndpoint(ctx, s.WorkspaceOrDefault(ctx), id))
}

// ListDeliveries returns one endpoint's immutable attempt history, newest
// first and keyset-paged. The endpoint is fetched (workspace-scoped) first, so
// an endpoint outside the acting workspace is refused before any history is
// read. Member read.
func (s *Service) ListDeliveries(ctx context.Context, ownerID, endpointID, cursor string, limit int) ([]DeliveryView, error) {
	return s.ListDeliveriesFiltered(ctx, ownerID, endpointID, DeliveryFilter{Cursor: cursor, Limit: limit})
}

// DeliveryFilter is Render's webhook-event history filter. SentAfter and
// SentBefore are strict bounds on each immutable attempt's send timestamp.
type DeliveryFilter struct {
	Cursor     string
	Limit      int
	SentAfter  time.Time
	SentBefore time.Time
	Status     string
}

func (s *Service) ListDeliveriesFiltered(ctx context.Context, ownerID, endpointID string, filter DeliveryFilter) ([]DeliveryView, error) {
	ctx, ep, err := s.scopeDeliveries(ctx, "webhooks.ListDeliveriesFiltered", ownerID, endpointID)
	if err != nil {
		return nil, err
	}
	return s.listDeliveriesFetched(ctx, ep, filter)
}

// scopeDeliveries scopes the endpoint's workspace, authorizes the member read,
// and loads the endpoint, in that order. Adapters call it before judging any
// filter argument so an unauthorized caller reads the authz refusal and an
// authorized caller naming a nonexistent endpoint reads 404/NOT_FOUND, never a
// 400 naming which filter argument was wrong. The verb is explicit so the
// denial audits as webhooks.ListDeliveriesFiltered, as the
// s.ListDeliveriesFiltered call recorded, instead of a closure's frame.
func (s *Service) scopeDeliveries(ctx context.Context, verb, ownerID, endpointID string) (context.Context, store.WebhookEndpoint, error) {
	ctx, err := s.scopeEndpoint(ctx, ownerID, endpointID)
	if err != nil {
		return ctx, store.WebhookEndpoint{}, err
	}
	if err := s.AuthorizeAs(ctx, verb, core.RelCanView); err != nil {
		return ctx, store.WebhookEndpoint{}, err
	}
	if s.Store == nil {
		return ctx, store.WebhookEndpoint{}, core.ErrWebhooksUnavailable
	}
	ep, err := s.Store.GetWebhookEndpoint(ctx, s.WorkspaceOrDefault(ctx), endpointID)
	if err != nil {
		return ctx, store.WebhookEndpoint{}, mapStoreErr(err)
	}
	return ctx, ep, nil
}

// deliveryWindow parses a webhook's events list's sentBefore and sentAfter as
// Render's schema decoder reads them: nil is open, and one that does not
// parse, "" included, is refused in its words, counting the other
// (core.SchemaDecodedTimes, read live 2026-12-25, w6/417).
// listDeliveriesFetched judges their order.
func deliveryWindow(sentBefore, sentAfter *string) (core.TimeWindow, error) {
	sent, err := core.SchemaDecodedTimes.ParseArgs([]string{"sentBefore", "sentAfter"}, []*string{sentBefore, sentAfter})
	if err != nil {
		return core.TimeWindow{}, err
	}
	return core.TimeWindow{Before: sent[0], After: sent[1]}, nil
}

// listDeliveriesFetched is ListDeliveriesFiltered past scope, authorization,
// and endpoint lookup: filter validation and the paged history read.
func (s *Service) listDeliveriesFetched(ctx context.Context, ep store.WebhookEndpoint, filter DeliveryFilter) ([]DeliveryView, error) {
	after, err := core.DecodeKeysetCursor(filter.Cursor)
	if err != nil {
		return nil, err
	}
	// Render's own answer is unread, as the reference account holds no
	// webhook: this is the one its other lists with this decoder give
	// (w6/m1173).
	if err := core.ValidateBoundOrder("sentAfter", filter.SentAfter, "sentBefore", filter.SentBefore); err != nil {
		return nil, err
	}
	if filter.Status != "" && filter.Status != DeliveryDelivered && filter.Status != DeliveryFailed {
		return nil, core.NewBadRequestError("WEBHOOK_DELIVERY_STATUS_INVALID",
			"status must be delivered or failed", map[string]any{"field": "status"})
	}
	// The store clamps limit to the shared page bounds (the ListServiceEvents
	// convention) — no second feature-side clamp.
	rows, err := s.Store.ListWebhookAttempts(ctx, store.WebhookAttemptFilter{
		EndpointID: ep.ID, SentAfter: filter.SentAfter, SentBefore: filter.SentBefore,
		Status: filter.Status, AfterAt: after.At, AfterKey: after.Key, Limit: filter.Limit,
	})
	if err != nil {
		return nil, err
	}
	out := make([]DeliveryView, 0, len(rows))
	for _, d := range rows {
		out = append(out, toDeliveryView(d, ep.URL))
	}
	return out, nil
}

const (
	WebhookResendIdempotencyKeyInvalidCode = "WEBHOOK_RESEND_IDEMPOTENCY_KEY_INVALID"
	WebhookEndpointNotFoundCode            = "WEBHOOK_ENDPOINT_NOT_FOUND"
	WebhookEndpointDisabledCode            = "WEBHOOK_ENDPOINT_DISABLED"
	WebhookDeliveryNotFoundCode            = "WEBHOOK_DELIVERY_NOT_FOUND"
	WebhookDeliveryPendingCode             = "WEBHOOK_DELIVERY_PENDING"
)

var resendIdempotencyKeyPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{7,127}$`)

// resendIdempotencyKeyInvalid refuses a key resendIdempotencyKeyPattern does
// not match. name is what the caller sent it as: the idempotencyKey argument
// of GraphQL and MCP, or REST's Idempotency-Key header (w34-routine/569).
func resendIdempotencyKeyInvalid(name string) error {
	return core.NewBadRequestError(WebhookResendIdempotencyKeyInvalidCode,
		name+" must be 8 to 128 letters, digits, dots, underscores, colons, or hyphens, and start with a letter or digit",
		map[string]any{"field": "idempotencyKey"})
}

// Resend reserves an immediate manual attempt for a previous exchange. The
// store owns the cross-replica idempotency boundary: repeating the same key for
// an endpoint returns the same reservation and cannot amplify sends. The
// source event id and exact payload remain attached to the logical notification;
// the worker supplies a fresh Standard Webhooks timestamp and signature when it
// claims this attempt.
func (s *Service) Resend(ctx context.Context, ownerID, endpointID, sourceAttemptID, idempotencyKey string) (_ DeliveryView, retErr error) {
	defer func() { s.Metrics.observeResend(retErr) }()
	ctx, err := s.scopeEndpoint(ctx, ownerID, endpointID)
	if err != nil {
		return DeliveryView{}, err
	}
	if err := s.AuthorizeTarget(ctx, core.RelCanManage, core.WebhookAttemptTarget(endpointID, sourceAttemptID)); err != nil {
		return DeliveryView{}, err
	}
	if s.Store == nil {
		return DeliveryView{}, core.ErrWebhooksUnavailable
	}
	tenantID := s.WorkspaceOrDefault(ctx)
	// The endpoint is found before the key is judged: a missing one is the
	// 404 the queued resend answers, whatever else is wrong (w34-routine/233).
	if _, err := s.Store.GetWebhookEndpoint(ctx, tenantID, endpointID); errors.Is(err, store.ErrNotFound) {
		return DeliveryView{}, endpointNotFound()
	} else if err != nil {
		return DeliveryView{}, err
	}
	if !resendIdempotencyKeyPattern.MatchString(idempotencyKey) {
		return DeliveryView{}, resendIdempotencyKeyInvalid("idempotencyKey")
	}
	requestedBy, err := s.actorSubject(ctx)
	if err != nil {
		return DeliveryView{}, err
	}
	attempt, err := s.Store.QueueWebhookResend(ctx, store.WebhookResendRequest{
		TenantID:        tenantID,
		EndpointID:      endpointID,
		SourceAttemptID: sourceAttemptID,
		RequestedBy:     requestedBy,
		IdempotencyKey:  idempotencyKey,
		RequestedAt:     s.Now(),
	})
	if err != nil {
		switch {
		case errors.Is(err, store.ErrWebhookEndpointNotFound):
			return DeliveryView{}, endpointNotFound()
		case errors.Is(err, store.ErrWebhookEndpointDisabled):
			return DeliveryView{}, core.NewConflictError(WebhookEndpointDisabledCode,
				"enable the webhook endpoint before resending a delivery", map[string]any{"id": endpointID})
		case errors.Is(err, store.ErrWebhookAttemptPending):
			return DeliveryView{}, core.NewConflictError(WebhookDeliveryPendingCode,
				"a pending delivery cannot be resent", map[string]any{"id": sourceAttemptID})
		case errors.Is(err, store.ErrNotFound):
			return DeliveryView{}, core.NewNotFoundError(WebhookDeliveryNotFoundCode,
				"webhook delivery not found", nil)
		default:
			return DeliveryView{}, err
		}
	}
	return toDeliveryView(attempt, ""), nil
}

// UpdateRequest is Update's input — Render's sparse PATCH (w3/m27):
// any nil field means "keep the current value". Each adapter maps its
// surface-native subscription field onto EventTypes before calling Update.
type UpdateRequest struct {
	Name       *string
	URL        *string
	EventTypes *[]string
	Enabled    *bool
}

// Update applies a sparse update to an endpoint (Render's PATCH contract,
// w3/m27). Non-nil fields replace the current value; omitted fields keep it.
// URL changes are re-validated; EventTypes changes are re-normalised.
// Admin-only (RelCanManage), matching Create and SetEnabled.
func (s *Service) Update(ctx context.Context, ownerID, id string, req UpdateRequest) (EndpointView, error) {
	ctx, err := s.scopeEndpoint(ctx, ownerID, id)
	if err != nil {
		return EndpointView{}, err
	}
	if err := s.AuthorizeTarget(ctx, core.RelCanManage, core.WebhookTarget(id)); err != nil {
		return EndpointView{}, err
	}
	if s.Store == nil {
		return EndpointView{}, core.ErrWebhooksUnavailable
	}
	patch := store.WebhookEndpointPatch{Enabled: req.Enabled}
	if req.Name != nil {
		name, err := normalizeName(*req.Name)
		if err != nil {
			return EndpointView{}, err
		}
		patch.Name = &name
	}
	var repointErr error
	if req.URL != nil {
		dest, host, err := parseDestination(*req.URL)
		if err != nil {
			return EndpointView{}, err
		}
		if err := s.destinationHost(ctx, host); err != nil {
			return EndpointView{}, err
		}
		// A delegated caller can echo an unchanged URL. Check the credential
		// class outside the database lock, but compare URLs in the UPDATE.
		repointErr = s.AuthorizeExportClass(ctx)
		patch.URL, patch.CanRepoint = &dest, repointErr == nil
	}
	if req.EventTypes != nil {
		types, err := normalizeEventTypes(*req.EventTypes)
		if err != nil {
			return EndpointView{}, err
		}
		patch.EventTypes = &types
	}
	workspaceID := s.WorkspaceOrDefault(ctx)
	var e store.WebhookEndpoint
	if patch.IsEmpty() {
		e, err = s.Store.GetWebhookEndpoint(ctx, workspaceID, id)
		if err != nil {
			return EndpointView{}, mapStoreErr(err)
		}
	} else {
		e, err = s.Store.UpdateWebhookEndpoint(ctx, workspaceID, id, patch)
		if err != nil {
			if repointErr != nil && errors.Is(err, store.ErrNotFound) {
				// Distinguish a failed URL condition from a missing or foreign row.
				if _, err := s.Store.GetWebhookEndpoint(ctx, workspaceID, id); err != nil {
					return EndpointView{}, mapStoreErr(err)
				}
				return EndpointView{}, repointErr
			}
			return EndpointView{}, mapEndpointWriteErr(err)
		}
	}
	// The echo agrees with Get/List: only a caller passing the reveal
	// predicate sees the exact destination and the signing secret, so a
	// non-repoint Update by a delegated caller cannot disclose the durable
	// secret the read verbs withhold. A repoint already passed
	// AuthorizeExportClass above, so its echo is unchanged.
	return s.named(ctx, toView(e, s.mayManageWorkspace(ctx, e.TenantID)))
}

// parseDestination validates a destination URL: absolute HTTPS, with a host
// and no userinfo. It returns the URL trimmed (what the store keeps and the
// sender POSTs to) and its host, for destinationHost. URL userinfo is refused
// outright (round-13 #7, the repo-URL invariant in store/api.go): a credential
// embedded in the URL would be stored verbatim and echoed to every workspace
// viewer through the read verbs.
func parseDestination(raw string) (string, string, error) {
	dest := strings.TrimSpace(raw)
	u, err := url.Parse(dest)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || !core.ValidOptionalPort(u.Port()) {
		return "", "", core.NewBadRequestError(WebhookURLInvalidCode,
			"url must be an absolute HTTPS URL", map[string]any{"field": "url"})
	}
	if u.User != nil {
		return "", "", core.NewBadRequestError(WebhookURLInvalidCode,
			"url must not embed credentials in userinfo; provider tokens belong in the destination's own auth layer",
			map[string]any{"field": "url"})
	}
	if len(dest) > store.MaxWebhookURLBytes {
		return "", "", core.NewBadRequestError(WebhookURLInvalidCode,
			fmt.Sprintf("url must be at most %d bytes", store.MaxWebhookURLBytes),
			map[string]any{"field": "url", "limit": store.MaxWebhookURLBytes})
	}
	return dest, u.Hostname(), nil
}

// WebhookURLNotPublicReason is the reason param of the WEBHOOK_URL_INVALID
// refusal of a destination host that is not a public address, so a client can
// tell it from a malformed URL.
const WebhookURLNotPublicReason = "not_public"

// destinationLookupTimeout bounds the DNS lookup a save makes of a
// destination host.
const destinationLookupTimeout = 3 * time.Second

// destinationHost refuses to save a destination whose host is not a public
// address: Render takes "a URL that's reachable over the public internet"
// (render.com/docs/webhooks). See publicHost.
func (s *Service) destinationHost(ctx context.Context, host string) error {
	if s.checkHost != nil {
		return s.checkHost(ctx, host)
	}
	return publicHost(ctx, host, systemLookup)
}

// publicHost refuses a host that is, or resolves to, a loopback, private,
// link-local or otherwise non-public address, and a single-label or local,
// internal or cluster-suffixed name (netutil.UnsafeOriginHost and
// UnsafeOriginIP, the policy the delivery dialer applies at every send). A
// name that does not resolve within destinationLookupTimeout is kept: no
// address of it can be judged, and every send to it fails visibly in the
// delivery history.
func publicHost(ctx context.Context, host string, lookup func(context.Context, string) ([]net.IP, error)) error {
	if netutil.UnsafeOriginHost(host) {
		return errDestinationNotPublic()
	}
	if net.ParseIP(host) != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, destinationLookupTimeout)
	defer cancel()
	ips, err := lookup(ctx, host)
	if err != nil {
		return nil
	}
	for _, ip := range ips {
		if netutil.UnsafeOriginIP(ip) {
			return errDestinationNotPublic()
		}
	}
	return nil
}

func systemLookup(ctx context.Context, host string) ([]net.IP, error) {
	return net.DefaultResolver.LookupIP(ctx, "ip", host)
}

func errDestinationNotPublic() error {
	return core.NewBadRequestError(WebhookURLInvalidCode,
		"url must be reachable over the public internet; private, loopback, link-local and cluster-internal hosts are refused",
		map[string]any{"field": "url", "reason": WebhookURLNotPublicReason})
}

// RedactedURL is the viewer-safe projection of a stored destination (round-13
// #7): the exact path/query of a webhook destination commonly carries the
// reusable capability itself (Slack/T000/B000/xxx, PagerDuty routing keys,
// ?token=…), and list/get are member reads — so anything beyond the
// scheme://host origin is collapsed. Admins (can_manage) still see the exact
// URL they configured.
func RedactedURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return raw // unparseable stored value: never improved, never widened
	}
	if (u.Path == "" || u.Path == "/") && u.RawQuery == "" && u.Fragment == "" && u.User == nil {
		return u.Scheme + "://" + u.Host
	}
	return u.Scheme + "://" + u.Host + "/…"
}

// maxDeliveryErrorBytes bounds what one failed attempt may persist as its
// diagnostic (round-14 #4): transport error text is member-facing display
// data, not an operator log — the delivery history renders it verbatim.
const maxDeliveryErrorBytes = 512

// SanitizeDeliveryError renders a delivery failure as member-safe evidence
// (round-14 #4): Go's http.Client returns *url.Error, whose message embeds the
// FULL request URL — and a destination's path/query commonly IS the capability
// — so an unredacted `Post "https://host/B000/xxx?token=…": dial tcp: …`
// persisted as last_error hands ordinary members what endpoint list/get
// reserve for admins (RedactedURL). The URL collapses to its origin; the
// inner transport error (dial, TLS, timeout) is diagnostic and URL-free. The
// result is byte-bounded so no error shape can smuggle a payload in bulk.
func SanitizeDeliveryError(err error) string {
	msg := err.Error()
	var ue *url.Error
	if errors.As(err, &ue) {
		msg = fmt.Sprintf("%s %q: %s", ue.Op, RedactedURL(ue.URL), ue.Err)
	}
	return boundUTF8(msg, maxDeliveryErrorBytes)
}

// scrubDeliveryEvidence collapses any literal occurrence of the exact
// destination URL inside delivery evidence (round-14 #4). Rows written before
// the worker sanitized at the write seam may carry it; new rows do not.
func scrubDeliveryEvidence(text, destURL string) string {
	if destURL == "" || !strings.Contains(text, destURL) {
		return text
	}
	return strings.ReplaceAll(text, destURL, RedactedURL(destURL))
}

// mayManageWorkspace reports whether the caller holds can_manage on the named
// tenant, with an authoritative (uncached) decision when the checker supports
// it — this decides whether the EXACT credential-bearing destination URL is
// revealed, so a just-demoted admin must not ride a cached positive. It also
// composes the relation's mapped OAuth capability (Identity.RequireCapability):
// a third-party human token carrying only bex.read is treated as NOT privileged
// even when OpenFGA grants the delegated admin's can_manage. Audit-silent, not
// Authorize: the read verbs' gate stays can_view (audited there), and a
// per-viewer denial audit row on every list would be noise, not signal (the
// sandbox isWorkspaceAdmin precedent).
func (s *Service) mayManageWorkspace(ctx context.Context, tenantID string) bool {
	if s.Authz == nil {
		return false // authz off: nobody is distinguished — redact for everyone
	}
	id, ok := core.IdentityFrom(ctx)
	if !ok {
		return false
	}
	if err := id.RequireCapability(core.RelCanManage); err != nil {
		return false
	}
	// The signing secret and full URL are the durable export Create gates on
	// the credential class; a delegated third-party token reads them redacted
	// (round 24, hardening of H-1's class). An Admin's API key reads them as
	// the Admin does, as on Render (w9/m481).
	if !id.MintClass() {
		if attributed, err := s.AttributedAPIKey(ctx); err != nil || !attributed {
			return false
		}
	}
	// A scoped key reads them only with Workspaces Read & write, whose
	// "Create, update, and delete webhooks" they are the credential of (w9/m496).
	if granted, err := s.KeyGrantAllows(ctx, core.KeyWorkspaceWebhooksManage); err != nil || !granted {
		return false
	}
	// HoldsFresh, not the raw checker: an API key's answer is capped by its
	// creator's (w9/m481).
	allowed, err := s.HoldsFresh(ctx, core.RelCanManage, core.WorkspaceObject(tenantID))
	return err == nil && allowed
}

func normalizeName(raw string) (string, error) {
	name, err := core.TrimmedLabel(raw) // control characters and over-long names are refused (w4/483)
	if err != nil {
		return "", err
	}
	if name == "" {
		return "", core.NewBadRequestError(WebhookNameInvalidCode,
			"name is required", map[string]any{"field": "name"})
	}
	return name, nil
}

// normalizeEventTypes validates and de-duplicates a subscription against
// subscribableEventTypes (the emitted vocabulary plus Render's unemitted
// OpenAPI enum values, w4/709), preserving canonical sorted order. Empty is
// stored as the compact Render representation of an all-current-and-future-
// events subscription.
func normalizeEventTypes(types []string) ([]string, error) {
	if len(types) == 0 {
		return []string{}, nil
	}
	asked := make(map[string]bool, len(types))
	for i, t := range types {
		if canonical, ok := legacyEventTypeAliases[t]; ok {
			t = canonical
		}
		if !slices.Contains(subscribableEventTypes, t) {
			// The entry's index, not its value: an API key pasted into the
			// list would come back in the error (w34-routine/433).
			return nil, core.NewBadRequestError(WebhookEventFilterInvalidCode,
				fmt.Sprintf("eventTypes[%d] is not a webhook event type", i), map[string]any{"field": "eventTypes"})
		}
		asked[t] = true
	}
	out := make([]string, 0, len(asked))
	for _, t := range subscribableEventTypes {
		if asked[t] {
			out = append(out, t)
		}
	}
	return out, nil
}

// endpointNotFound is a resend's 404 for an endpoint the workspace does not
// have. It carries no id: the caller's id names nothing, and repeating it
// in params would hand back whatever was pasted there (w34-routine/469).
func endpointNotFound() error {
	return core.NewNotFoundError(WebhookEndpointNotFoundCode, "webhook endpoint not found", nil)
}

// mapStoreErr maps the store's missing endpoint onto core's not-found so the
// adapters' shared error mapping applies (the registrycreds pattern).
func mapStoreErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, store.ErrNotFound) {
		return core.NotFound("webhook endpoint")
	}
	return err
}
