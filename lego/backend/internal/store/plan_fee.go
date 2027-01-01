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
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// plan_fee.go keeps what a workspace plan's monthly fee and its waiver are
// computed from (w4/m689, docs/ADR030 §2, §19). workspace_plan_periods holds
// one row per stretch of time a workspace held a plan, which a trigger on
// tenants writes (migration 0488), and the instant that stretch is charged
// from. Only three writes set that instant: a customer's upgrade and new
// workspace (startPlanFeeTx), and a recorded notice (RecordPlanFeeNotice).

// PlanFeePeriod is a stretch of time a workspace held a plan whose fee has a
// start date.
type PlanFeePeriod struct {
	WorkspaceID string
	Plan        string
	StartedAt   time.Time
	// EndedAt is zero while the workspace is on the plan.
	EndedAt time.Time
	// ChargedFrom is the instant the fee is charged from; it can be later than
	// EndedAt, and the period then owes nothing.
	ChargedFrom time.Time
}

// PlanFeeKey is one workspace's fee (UsageKindPlanFeeMicroUSD) or waiver
// (UsageKindPlanFeeWaivedMicroUSD) of one plan.
type PlanFeeKey struct {
	WorkspaceID, Kind, Plan string
}

// PlanFeeLive reports whether the plan fees are charged at at: PlanFeeStart is
// set and has passed.
func (s *PGStore) PlanFeeLive(at time.Time) bool {
	return !s.PlanFeeStart.IsZero() && !at.Before(s.PlanFeeStart)
}

// startPlanFeeTx charges the workspace's current plan from now, for a customer
// who just chose it. It does nothing before the fees are live, and nothing to
// a workspace that owes no fee of its own. A date already set is kept when it
// is earlier, so an upgrade between paid plans leaves no free gap.
func (s *PGStore) startPlanFeeTx(ctx context.Context, tx pgx.Tx, workspaceID string) error {
	if !s.PlanFeeLive(time.Now()) {
		return nil
	}
	_, err := tx.Exec(ctx, `
		UPDATE workspace_plan_periods SET fee_from = LEAST(fee_from, now())
		WHERE workspace_id = $1 AND ended_at IS NULL AND NOT fee_exempt AND plan <> '`+PlanHobby+`'`, workspaceID)
	return err
}

// PlanFeePeriods returns the periods with a fee start date that overlap
// [from, to), of one workspace or, for "", of every workspace, ordered by
// workspace and start.
func (s *PGStore) PlanFeePeriods(ctx context.Context, workspaceID string, from, to time.Time) ([]PlanFeePeriod, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT workspace_id, plan, started_at, ended_at, fee_from
		FROM workspace_plan_periods
		WHERE fee_from IS NOT NULL AND ($1 = '' OR workspace_id = $1)
		  AND started_at < $3 AND (ended_at IS NULL OR ended_at > $2)
		ORDER BY workspace_id, started_at`, workspaceID, from.UTC(), to.UTC())
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (PlanFeePeriod, error) {
		var p PlanFeePeriod
		var ended *time.Time
		err := row.Scan(&p.WorkspaceID, &p.Plan, &p.StartedAt, &ended, &p.ChargedFrom)
		p.StartedAt, p.EndedAt, p.ChargedFrom = p.StartedAt.UTC(), timeOrZero(ended).UTC(), p.ChargedFrom.UTC()
		return p, err
	})
}

// PlanFeesRecorded sums the plan fee and waiver rows already written for
// month, of one workspace or, for "", of every workspace. Both legs count,
// since a one-month hot window compacts a month before its fees are written.
func (s *PGStore) PlanFeesRecorded(ctx context.Context, workspaceID string, month time.Time) (map[PlanFeeKey]int64, error) {
	from := MonthStartUTC(month)
	rows, err := s.Pool.Query(ctx, `
		SELECT workspace_id, kind, tier, sum(quantity)::bigint FROM (
			SELECT workspace_id, kind, tier, quantity FROM usage_hourly
			 WHERE resource_kind = $7 AND kind IN ($2, $3) AND window_start >= $4 AND window_start < $5
			UNION ALL
			SELECT workspace_id, kind, tier, quantity FROM usage_monthly
			 WHERE resource_kind = $7 AND kind IN ($2, $3) AND month = $6::date
		) u
		WHERE $1 = '' OR workspace_id = $1
		GROUP BY workspace_id, kind, tier`,
		workspaceID, UsageKindPlanFeeMicroUSD, UsageKindPlanFeeWaivedMicroUSD, from, from.AddDate(0, 1, 0), monthDate(month), ResourceKindWorkspacePlan)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[PlanFeeKey]int64{}
	for rows.Next() {
		var key PlanFeeKey
		var total int64
		if err := rows.Scan(&key.WorkspaceID, &key.Kind, &key.Plan, &total); err != nil {
			return nil, err
		}
		out[key] = total
	}
	return out, rows.Err()
}

// RecordServiceMonths records every workspace that holds a service created
// before month ended as having held one in it: each App in any state, and the
// datastores' workspaces the caller lists. Called through the month, it leaves
// a record a deleted service does not take with it.
func (s *PGStore) RecordServiceMonths(ctx context.Context, month time.Time, datastoreWorkspaces []string) error {
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO workspace_service_months (workspace_id, month)
		SELECT t.id, $1::date FROM tenants t
		WHERE t.id = ANY($3::text[])
		   OR EXISTS (SELECT 1 FROM apps a WHERE a.tenant_id = t.id AND `+serviceAppsOnly+` AND a.created_at < $2)
		ON CONFLICT DO NOTHING`, monthDate(month), MonthStartUTC(month).AddDate(0, 1, 0), nonNil(datastoreWorkspaces))
	return err
}

// activityMethods are the sign-ins and credentials of a workspace's members
// and API keys: an audit event by any other caller is bex's own.
var activityMethods = []string{
	core.MethodSession, core.MethodOAuth2, core.MethodSSH, core.MethodShell, core.MethodAgentAttach,
	core.MethodSandboxExec, core.MethodSandboxConnect, core.MethodSandboxFileConnect, core.MethodS3Key,
}

// WorkspaceIdleInMonth reports whether the workspace held no service and saw
// no activity in month (docs/ADR030 §19), for an organization's primary with
// every workspace of the organization and the organization itself: services as
// RecordServiceMonths recorded them, activity as an allowed audit event of a
// member or an API key other than a sign-in or sign-out.
func (s *PGStore) WorkspaceIdleInMonth(ctx context.Context, workspaceID string, month time.Time) (bool, error) {
	from := MonthStartUTC(month)
	var idle bool
	err := s.Pool.QueryRow(ctx, `
		WITH scope AS (
			SELECT t.id FROM tenants t WHERE t.id = $1
			UNION
			SELECT o.id FROM tenants p JOIN tenants o ON o.organization_id = p.organization_id WHERE p.id = $1
		)
		SELECT NOT EXISTS (
			SELECT 1 FROM workspace_service_months m JOIN scope ON scope.id = m.workspace_id WHERE m.month = $2::date
		) AND NOT EXISTS (
			SELECT 1 FROM audit_events e
			WHERE e.workspace_id IN (SELECT id FROM scope UNION ALL SELECT organization_id FROM tenants WHERE id = $1)
			  AND e.at >= $3 AND e.at < $4
			  AND e.outcome = '`+string(core.AuditAllowed)+`' AND e.caller_method = ANY($5)
			  AND e.verb <> ALL($6)
		)`, workspaceID, monthDate(month), from, from.AddDate(0, 1, 0), activityMethods,
		[]string{core.AuditVerbLogin, core.AuditVerbLogout}).Scan(&idle)
	return idle, err
}

// PlanFeeNotice is an email a workspace is owed before its plan fee starts.
type PlanFeeNotice struct {
	WorkspaceID   string
	WorkspaceName string
	Plan          string
	// PeriodStart identifies the plan period the notice is about.
	PeriodStart time.Time
}

// ClaimPlanFeeNotices claims for lease every workspace whose current plan is
// one of plans and has no fee start date, and returns them: the workspaces
// that were on the plan before its fee was charged, and those that stopped
// being exempt. Another replica, or this one after a failed send, claims one
// again only once the lease is over.
func (s *PGStore) ClaimPlanFeeNotices(ctx context.Context, plans []string, lease time.Duration) ([]PlanFeeNotice, error) {
	rows, err := s.Pool.Query(ctx, `
		UPDATE workspace_plan_periods p
		SET fee_notice_claimed_until = now() + make_interval(secs => $2)
		FROM tenants t
		WHERE t.id = p.workspace_id
		  AND p.ended_at IS NULL AND NOT p.fee_exempt AND p.fee_from IS NULL AND p.plan = ANY($1)
		  AND (p.fee_notice_claimed_until IS NULL OR p.fee_notice_claimed_until <= now())
		RETURNING p.workspace_id, COALESCE(NULLIF(t.display_name, ''), t.name), p.plan, p.started_at`, plans, lease.Seconds())
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (PlanFeeNotice, error) {
		var n PlanFeeNotice
		err := row.Scan(&n.WorkspaceID, &n.WorkspaceName, &n.Plan, &n.PeriodStart)
		return n, err
	})
}

// RecordPlanFeeNotice records that the notice reached the workspace at sentAt
// and charges its plan from chargedFrom. A period that ended or got a date
// meanwhile is left alone: the customer changed the plan, and that change
// settled the date.
func (s *PGStore) RecordPlanFeeNotice(ctx context.Context, n PlanFeeNotice, sentAt, chargedFrom time.Time) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE workspace_plan_periods
		SET fee_notice_sent_at = $3, fee_from = $4, fee_notice_claimed_until = NULL
		WHERE workspace_id = $1 AND started_at = $2 AND ended_at IS NULL AND NOT fee_exempt AND fee_from IS NULL`,
		n.WorkspaceID, n.PeriodStart, sentAt.UTC(), chargedFrom.UTC())
	return err
}
