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

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// cron_minimum.go keeps what the cron job minimum (w9/m448, docs/ADR030 §
// Cron job minimum) is computed from: which cron jobs were active in each
// calendar month, and their run time there.

// CronJobMonth is one cron job seen active in a month, with its run seconds
// there by tier (empty when it ran nothing): SecondsByTier holds pre-cutover
// instance_seconds rows and CronSecondsByTier holds post-cutover
// cron_instance_seconds rows (w4/m715).
type CronJobMonth struct {
	WorkspaceID       string
	ServiceID         string
	SecondsByTier     map[string]int64
	CronSecondsByTier map[string]int64
}

func monthDate(month time.Time) string { return MonthStartUTC(month).Format(time.DateOnly) }

// RecordActiveCronJobs records every cron job that is active now, deployed at
// least once and not suspended, as active in month: one that never had a
// deploy has nothing to run (w7/125). A cron job deleted later in the month
// keeps its record, so its month still owes the minimum.
func (s *PGStore) RecordActiveCronJobs(ctx context.Context, month time.Time) error {
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO cron_minimum_months (service_id, workspace_id, month)
		SELECT a.id, a.tenant_id, $2::date
		FROM apps a
		WHERE a.type = $1 AND `+serviceAppsOnly+` AND NOT a.suspended AND NOT a.creation_pending
		  AND EXISTS (SELECT 1 FROM deploys p WHERE p.app_id = a.id)
		ON CONFLICT DO NOTHING`, appv1alpha1.TypeCronJob, monthDate(month))
	return err
}

// CronJobMonths returns every cron job recorded active in month, with its
// pre-cutover instance_seconds and post-cutover cron_instance_seconds in the
// month by tier, ordered by workspace and service. Both legs count, hourly
// and the monthly leg compaction folds into, like every other month reader:
// with a one-month hot window the clamp folds a month's hourly rows from
// the next month's first day, before the month's minimum is charged, and
// reading hourly alone then undercounts the runs the top-up credits.
func (s *PGStore) CronJobMonths(ctx context.Context, month time.Time) ([]CronJobMonth, error) {
	from := MonthStartUTC(month)
	rows, err := s.Pool.Query(ctx, `
		SELECT m.workspace_id, m.service_id, u.kind, u.tier, COALESCE(sum(u.quantity), 0)::bigint
		FROM cron_minimum_months m
		LEFT JOIN (
			SELECT service_id, kind, tier, quantity FROM usage_hourly
			 WHERE resource_kind = $1 AND kind IN ($2, $3)
			   AND window_start >= $4 AND window_start < $5
			UNION ALL
			SELECT service_id, kind, tier, quantity FROM usage_monthly
			 WHERE resource_kind = $1 AND kind IN ($2, $3) AND month = $6::date
		) u ON u.service_id = m.service_id
		WHERE m.month = $6::date
		GROUP BY m.workspace_id, m.service_id, u.kind, u.tier
		ORDER BY m.workspace_id, m.service_id, u.kind, u.tier`,
		ResourceKindService, UsageKindInstanceSeconds, UsageKindCronInstanceSeconds, from, from.AddDate(0, 1, 0), monthDate(month))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CronJobMonth
	for rows.Next() {
		var workspace, service string
		var kind, tier *string
		var seconds int64
		if err := rows.Scan(&workspace, &service, &kind, &tier, &seconds); err != nil {
			return nil, err
		}
		if n := len(out); n == 0 || out[n-1].ServiceID != service || out[n-1].WorkspaceID != workspace {
			out = append(out, CronJobMonth{
				WorkspaceID:       workspace,
				ServiceID:         service,
				SecondsByTier:     map[string]int64{},
				CronSecondsByTier: map[string]int64{},
			})
		}
		if kind != nil && tier != nil && seconds > 0 {
			if *kind == UsageKindCronInstanceSeconds {
				out[len(out)-1].CronSecondsByTier[*tier] += seconds
			} else {
				out[len(out)-1].SecondsByTier[*tier] += seconds
			}
		}
	}
	return out, rows.Err()
}

// InsertCronMinimum writes one cron job's top-up row unless the row exists:
// once written it may already be on its way to Stripe, so it is never
// rewritten.
func (s *PGStore) InsertCronMinimum(ctx context.Context, row HourlyRow) error {
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO usage_hourly (workspace_id, service_id, kind, tier, resource_kind, window_start, quantity)
		VALUES ($1, $2, $3, '', $4, $5, $6)
		ON CONFLICT (resource_kind, service_id, kind, tier, window_start) DO NOTHING`,
		row.WorkspaceID, row.ServiceID, UsageKindCronMinimumMicroUSD, ResourceKindService, row.WindowStart.UTC(), row.Quantity)
	return err
}
