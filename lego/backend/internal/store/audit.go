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
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// DefaultAuditPageSize/MaxAuditPageSize bound ListAuditEvents' page —
// Render's audit-specific limit param (default 20, maximum 1000; captured
// from the public OpenAPI's auditLogLimitParam, w4/m26 — note the cap is
// audit-specific, NOT the general core.MaxPageLimit of 100).
const (
	DefaultAuditPageSize = 20
	MaxAuditPageSize     = 1000
)

// AuditRow is one persisted audit_events row.
type AuditRow struct {
	ID           string
	WorkspaceID  string
	Caller       string
	CallerMethod string
	Verb         string
	Resource     string
	// Target is the resource the verb acted ON ("service:my-api",
	// core.ServiceTarget) — empty for a workspace-wide verb. Resource is what the
	// verb was authorized AGAINST (the workspace); Target is what it changed.
	Target string
	// TargetName is the resource's display name when a typed datastore effect
	// needs it for Render's thin webhook payload.
	TargetName string
	Outcome    string
	At         time.Time
	// MaintenanceModeTo is Render's MaintenanceModeEnabledEvent metadata.to.
	// It is nil for every other audit verb.
	MaintenanceModeTo *bool
	// RoleFrom/RoleTo are the team-membership verbs' typed role detail
	// (w1/m33, migration 0040): ChangeRole records old→new, Invite/AcceptInvite
	// record RoleTo alone. Nil for every other verb and for pre-0040 rows.
	// RevokedKeyCount is how many API keys a membership removal revoked
	// (w2/m163). Nil for every other verb; 0 means the member had none.
	RevokedKeyCount *int32
	RoleFrom        *string
	RoleTo          *string
	// Relation is the RelCan… the decision was made against. Empty on typed
	// system events and pre-0088 rows.
	Relation string
	// OAuthClientID / OAuthAudience / OAuthScopes are the verified grant
	// facts for a human OAuth caller. Empty on session, machine, system, and
	// pre-0088 rows.
	OAuthClientID string
	OAuthAudience string
	OAuthScopes   []string
	// OAuthGrantScopes are the scopes of the grant a GrantOAuthAccessEvent
	// records (w4/m454, migration 0287); nil for every other verb.
	OAuthGrantScopes []string
	// The facts a rename, a custom-domain verb and an env-group link record
	// (w4/m337, w4/563): empty for every other verb and for older rows.
	DisplayNameFrom string
	DisplayNameTo   string
	Domain          string
	EnvGroupID      string
	EnvGroupName    string
	// RepoFrom/RepoTo are a followed repository rename's URLs (migration
	// 0298, w10/m490); empty on every other row.
	RepoFrom string
	RepoTo   string

	OverlappingDeployPolicy string

	// TwoFactorRequiredTo is the value a workspace admin set the two-factor
	// requirement TO (migration 0261); nil for every other verb.
	TwoFactorRequiredTo *bool
	// GoogleLoginRequiredTo is the value a workspace admin set the
	// Google-login requirement TO (w7/m465). Nil for every other verb.
	GoogleLoginRequiredTo *bool
	// LoginMethodsFrom and LoginMethodsTo are the allowed login methods an
	// Org Owner changed the org's from and to (w1/m792, migration 0373). Nil
	// for every other verb.
	LoginMethodsFrom *string
	LoginMethodsTo   *string
	// SourceIP and UserAgent are where the actor acted from (migration 0283,
	// w9/m450); empty on rows no request of the actor caused, on older rows and
	// on those ClearAuditSources reached.
	SourceIP  string
	UserAgent string
	// InstanceID is the service instance a shell session ran on (migration
	// 0289, w9/m451); empty on every other row.
	InstanceID string
	// EnvVarKeys are the variable names an env var row created, changed or
	// deleted (migration 0285, w9/m449); nil on every other row.
	EnvVarKeys []string
	// SecretFileNames are the secret files an environment group's env var row
	// names beside them (migration 0456, w9-routine/100); nil on every other row.
	SecretFileNames []string
}

// AuditFilter narrows ListAuditEvents: Since/Until bound At inclusively
// (Render's startTime/endTime); Cursor resumes strictly after a previously
// returned row's id (keyset paging, stable under concurrent inserts — unlike
// an OFFSET); Limit caps the page (<1 or >MaxAuditPageSize clamps to
// DefaultAuditPageSize). OldestFirst flips the order (Render's
// direction=forward, w4/013) — note a cursor's meaning follows the direction
// it is paged under: the same row id resumes strictly older rows backward and
// strictly newer rows forward. Verbs, when non-nil, keeps only the rows whose
// verb is one of them, inside the query so Limit and Cursor keep their meaning
// (w22/m903); nil reads every verb.
type AuditFilter struct {
	Since       time.Time
	Until       time.Time
	Cursor      string
	Limit       int
	OldestFirst bool
	Verbs       []string
}

// workspaceOf extracts the tenant component of an OpenFGA workspace object
// ("workspace:tea-abc" -> "tea-abc"). Every Authorize/AuthorizeOn call passes
// a core.WorkspaceObject, so this always matches; an unshaped resource (should
// never happen) falls back to the raw string rather than failing the write.
func workspaceOf(resource string) string {
	_, id, ok := strings.Cut(resource, ":")
	if !ok {
		return resource
	}
	return id
}

// Record persists one audit event — *PGStore structurally satisfies
// core.AuditSink (Record(ctx, core.AuditEvent) error), so the composition root
// wires it directly onto core.Base.Audit (cmd/api/main.go) with no adapter
// type needed.
func (s *PGStore) Record(ctx context.Context, ev core.AuditEvent) error {
	return insertAuditEvent(ctx, s.Pool, ev)
}

// RecordAll persists evs in one transaction, all or none: *PGStore is
// core.AuditBatchSink, for rows that record one fact (a plan change and the
// edge-cache toggle it caused, w9/088).
func (s *PGStore) RecordAll(ctx context.Context, evs []core.AuditEvent) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		for _, ev := range evs {
			if err := insertAuditEvent(ctx, tx, ev); err != nil {
				return err
			}
		}
		return nil
	})
}

var _ core.AuditBatchSink = (*PGStore)(nil)

// indexedNameMaxBytes bounds a service's, a Postgres's or a Key Value's name,
// which itself has no limit, in a row written or read once per event. A btree
// index takes no value over about 2,700 bytes and would lose the row.
const indexedNameMaxBytes = 1024

// insertAuditEvent writes one audit row through the pool or a transaction.
func insertAuditEvent(ctx context.Context, q interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}, ev core.AuditEvent) error {
	_, err := q.Exec(ctx, `
		INSERT INTO audit_events (id, workspace_id, caller, caller_method, verb, resource, target, target_name, outcome, at,
		    maintenance_mode_to, plan_from, plan_to, instance_count_from, instance_count_to,
		    autoscaling_min_from, autoscaling_max_from, autoscaling_min_to, autoscaling_max_to, auto_deploy_enabled,
		    role_from, role_to, billing_excluded_to, revoked_key_count,
		    relation, oauth_client_id, oauth_audience, oauth_scopes,
		    project_from, project_to, environment_from, environment_to,
		    high_availability_enabled, connection_pool_enabled, disk_size_gb, maxmemory_policy, persistence_mode,
		    disk_id, disk_size_from_gb, maintenance_uri_from, maintenance_uri_to, auto_deploy_reason, auto_deploy_trigger,
		    env_group_id, env_group_name,
		    autoscaling_cpu_from, autoscaling_cpu_to, autoscaling_memory_from, autoscaling_memory_to,
		    display_name_from, display_name_to, domain, autoscaling_enabled_from, edge_cache_enabled_to,
		    two_factor_required_to, read_replicas_from, read_replicas_to, source_ip, user_agent,
		    env_var_keys, feed_only, oauth_grant_scopes, instance_id, google_login_required_to, repo_from, repo_to,
		    build_source_from, build_source_to, login_methods_from, login_methods_to, disk_snapshot_created_at, overlapping_deploy_policy, service_event_actor, disk_autoscaling_enabled, export_id, secret_file_names,
		    suspender_actor)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24, $25, $26, $27, $28, $29, $30, $31, $32, $33, $34, $35, $36, $37, $38, $39, $40, $41, $42, $43, $44, $45, $46, $47, $48, $49, $50, $51, $52, $53, $54, $55, $56, $57, $58, $59, $60, $61, $62, $63, $64, $65, $66, $67, $68, $69, $70, $71, $72, $73, $74, $75, $76, $77)
		ON CONFLICT DO NOTHING`,
		auditID(ev), workspaceOf(ev.Resource), ev.Caller, ev.CallerMethod, ev.Verb, ev.Resource, ev.Target, core.BoundText(ev.TargetName, indexedNameMaxBytes), string(ev.Outcome), ev.At,
		ev.MaintenanceModeTo,
		ev.PlanFrom, ev.PlanTo,
		ev.InstanceCountFrom, ev.InstanceCountTo,
		ev.AutoscalingMinFrom, ev.AutoscalingMaxFrom, ev.AutoscalingMinTo, ev.AutoscalingMaxTo,
		ev.AutoDeployEnabled,
		ev.RoleFrom, ev.RoleTo, ev.BillingExcludedTo, ev.RevokedKeyCount,
		nullIfEmpty(ev.Relation), nullIfEmpty(ev.OAuthClientID), nullIfEmpty(ev.OAuthAudience), nullIfEmptyScopes(ev.OAuthScopes),
		ev.ProjectFrom, ev.ProjectTo, ev.EnvironmentFrom, ev.EnvironmentTo,
		ev.HighAvailabilityEnabled, ev.ConnectionPoolEnabled, ev.DiskSizeGB, ev.MaxmemoryPolicy, ev.PersistenceMode,
		nullIfEmpty(ev.DiskID), ev.DiskSizeFromGB, ev.MaintenanceURIFrom, ev.MaintenanceURITo, ev.AutoDeployReason, ev.AutoDeployTrigger,
		nullIfEmpty(ev.EnvGroupID), nullIfEmpty(ev.EnvGroupName),
		ev.AutoscalingCPUFrom, ev.AutoscalingCPUTo, ev.AutoscalingMemoryFrom, ev.AutoscalingMemoryTo,
		nullIfEmpty(core.BoundText(ev.DisplayNameFrom, indexedNameMaxBytes)), nullIfEmpty(core.BoundText(ev.DisplayNameTo, indexedNameMaxBytes)), nullIfEmpty(ev.Domain), ev.AutoscalingEnabledFrom, ev.EdgeCacheEnabledTo,
		ev.TwoFactorRequiredTo, ev.ReadReplicasFrom, ev.ReadReplicasTo, nullIfEmpty(ev.SourceIP), nullIfEmpty(storable(ev.UserAgent)),
		nullIfEmptyScopes(ev.EnvVarKeys), ev.FeedOnly, nullIfEmptyScopes(ev.OAuthGrantScopes), nullIfEmpty(ev.InstanceID), ev.GoogleLoginRequiredTo,
		nullIfEmpty(ev.RepoFrom), nullIfEmpty(ev.RepoTo),
		nullIfEmpty(ev.BuildSourceFrom), nullIfEmpty(ev.BuildSourceTo), ev.LoginMethodsFrom, ev.LoginMethodsTo, ev.DiskSnapshotCreatedAt, nullIfEmpty(ev.OverlappingDeployPolicy),
		nullIfEmpty(ev.ServiceEventActor), ev.DiskAutoscalingEnabled, nullIfEmpty(ev.ExportID), nullIfEmptyScopes(ev.SecretFileNames),
		nullIfEmpty(ev.SuspenderActor))
	return err
}

// auditID is ev's own id when the writer derived one, else a fresh one. Record's
// ON CONFLICT names no target on purpose: a target needs SELECT on its columns,
// and the ssh-gateway's scoped role may only INSERT audit rows.
func auditID(ev core.AuditEvent) string {
	if ev.ID != "" {
		return ev.ID
	}
	return ids.New(ids.Audit)
}

func nullIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func nullIfEmptyScopes(scopes []string) []string {
	if len(scopes) == 0 {
		return nil
	}
	return scopes
}

const auditColumns = `id, workspace_id, caller, caller_method, verb, resource, target, target_name, outcome, at, maintenance_mode_to, role_from, role_to, revoked_key_count, relation, oauth_client_id, oauth_audience, oauth_scopes,
	display_name_from, display_name_to, domain, env_group_id, env_group_name, two_factor_required_to, source_ip, user_agent, env_var_keys,
	oauth_grant_scopes, instance_id, google_login_required_to, repo_from, repo_to, login_methods_from, login_methods_to, overlapping_deploy_policy, secret_file_names`

func scanAuditRow(row pgx.Row) (AuditRow, error) {
	var r AuditRow
	var relation, oauthClientID, oauthAudience, nameFrom, nameTo, domain, groupID, groupName, sourceIP, userAgent, instanceID, repoFrom, repoTo, overlappingDeployPolicy *string
	err := row.Scan(&r.ID, &r.WorkspaceID, &r.Caller, &r.CallerMethod, &r.Verb, &r.Resource, &r.Target, &r.TargetName, &r.Outcome, &r.At, &r.MaintenanceModeTo, &r.RoleFrom, &r.RoleTo, &r.RevokedKeyCount, &relation, &oauthClientID, &oauthAudience, &r.OAuthScopes,
		&nameFrom, &nameTo, &domain, &groupID, &groupName, &r.TwoFactorRequiredTo, &sourceIP, &userAgent, &r.EnvVarKeys, &r.OAuthGrantScopes, &instanceID, &r.GoogleLoginRequiredTo,
		&repoFrom, &repoTo, &r.LoginMethodsFrom, &r.LoginMethodsTo, &overlappingDeployPolicy, &r.SecretFileNames)
	if err != nil {
		return AuditRow{}, err
	}
	for dst, src := range map[*string]*string{
		&r.Relation: relation, &r.OAuthClientID: oauthClientID, &r.OAuthAudience: oauthAudience,
		&r.DisplayNameFrom: nameFrom, &r.DisplayNameTo: nameTo, &r.Domain: domain, &r.EnvGroupID: groupID, &r.EnvGroupName: groupName,
		&r.SourceIP: sourceIP, &r.UserAgent: userAgent, &r.InstanceID: instanceID,
		&r.RepoFrom: repoFrom, &r.RepoTo: repoTo, &r.OverlappingDeployPolicy: overlappingDeployPolicy,
	} {
		if src != nil {
			*dst = *src
		}
	}
	return r, nil
}

// ListAuditEvents returns workspaceID's audit trail — newest-first by
// default, oldest-first with filter.OldestFirst — honoring filter's time
// bounds/cursor/limit — the one query the REST and GraphQL read fragments
// (internal/audit) both delegate to, so they can't diverge.
func (s *PGStore) ListAuditEvents(ctx context.Context, workspaceID string, filter AuditFilter) ([]AuditRow, error) {
	limit := filter.Limit
	if limit < 1 || limit > MaxAuditPageSize {
		limit = DefaultAuditPageSize
	}
	// A feed_only row's change is reported by the Render-named rows recorded
	// beside it (w9/m449).
	query := `SELECT ` + auditColumns + ` FROM audit_events WHERE workspace_id = $1 AND NOT feed_only`
	args := []any{workspaceID}
	if !filter.Since.IsZero() {
		args = append(args, filter.Since)
		query += fmt.Sprintf(" AND at >= $%d", len(args))
	}
	if !filter.Until.IsZero() {
		args = append(args, filter.Until)
		query += fmt.Sprintf(" AND at <= $%d", len(args))
	}
	if filter.Verbs != nil {
		args = append(args, filter.Verbs)
		query += fmt.Sprintf(" AND verb = ANY($%d)", len(args))
	}
	query, args = pageKeyset(query, args, "audit_events", "at", "workspace_id = $1 AND NOT feed_only", filter.Cursor, limit, filter.OldestFirst)

	rows, err := s.Pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AuditRow
	for rows.Next() {
		r, err := scanAuditRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// PurgeAuditEvents deletes every row older than before, the log's own
// retention (internal/audit, BEX_AUDIT_EVENT_RETENTION_DAYS), mirroring
// CompactUsage's atomic, idempotent delete.
func (s *PGStore) PurgeAuditEvents(ctx context.Context, before time.Time) (int64, error) {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM audit_events WHERE at < $1`, before)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// PurgeUnlistedAuditEvents deletes the rows older than before that no audit log
// lists: a deleted workspace's or organization's, an agent session's, and a
// refusal's that named no workspace. The default workspace has no tenants row
// and is never deleted, so its rows stay. The recursive term steps the
// (workspace_id, at) index from one key to the next, so the sweep reads one
// entry per log and not every row a log keeps.
func (s *PGStore) PurgeUnlistedAuditEvents(ctx context.Context, before time.Time) (int64, error) {
	tag, err := s.Pool.Exec(ctx, `
		WITH RECURSIVE logs AS (
		    (SELECT workspace_id FROM audit_events ORDER BY workspace_id LIMIT 1)
		    UNION ALL
		    SELECT (SELECT a.workspace_id FROM audit_events a WHERE a.workspace_id > logs.workspace_id ORDER BY a.workspace_id LIMIT 1)
		    FROM logs WHERE logs.workspace_id IS NOT NULL
		)
		DELETE FROM audit_events e USING logs
		WHERE e.workspace_id = logs.workspace_id AND e.at < $1
		  AND logs.workspace_id <> $2
		  AND NOT EXISTS (SELECT 1 FROM tenants t WHERE t.id = logs.workspace_id)
		  AND NOT EXISTS (SELECT 1 FROM organizations o WHERE o.id = logs.workspace_id)`,
		before, core.DefaultTenant)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// ClearAuditSources empties the client address and user agent of the rows older
// than before, which stay in the log without them (ADR086).
func (s *PGStore) ClearAuditSources(ctx context.Context, before time.Time) (int64, error) {
	tag, err := s.Pool.Exec(ctx, `
		UPDATE audit_events SET source_ip = NULL, user_agent = NULL
		WHERE at < $1 AND (source_ip IS NOT NULL OR user_agent IS NOT NULL)`, before)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// OldestAuditEvent is the time of the oldest row stored, zero when none is.
func (s *PGStore) OldestAuditEvent(ctx context.Context) (time.Time, error) {
	var at time.Time
	err := s.Pool.QueryRow(ctx, `SELECT at FROM audit_events ORDER BY at LIMIT 1`).Scan(&at)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, nil
	}
	return at, err
}
