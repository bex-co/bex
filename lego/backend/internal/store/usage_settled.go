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
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// usage_settled.go decides when a usage_hourly row is settled: no meter can
// still write its hour, so the Stripe export may send it minutes after the
// hour ends instead of at the 48-hour ceiling (w2/m1204, ADR040 §3). Each kind
// has its own predicate, and a kind with none waits for the ceiling:
//
//   - the rollup's kinds: the workspace's watermark for the kind, which the
//     rollup writes after each complete pass from its coverage streams
//     (usage_settled_watermarks);
//   - disk and custom domains: one fleet watermark each, from the meter's own
//     cursor (workspace "");
//   - the sandbox kinds: the state their meters already keep (the phase
//     cursor, the CPU intervals, the storage objects);
//   - the cron minimum: always, since it is written once and never again.
//
// egress_bytes also waits for the ceiling in a workspace that has object storage:
// its downloads are read from access logs that arrive hours late, and a
// service's later row exported before them would spend the same allowance.

// UsageSettledWatermark says every meter that writes WorkspaceID's rows of
// Kind has finished with every hour that starts before SettledBefore.
// WorkspaceID "" covers every workspace, for a meter that runs fleet-wide
// behind one cursor.
type UsageSettledWatermark struct {
	WorkspaceID   string
	Kind          string
	SettledBefore time.Time
}

// FleetWatermark is the WorkspaceID of a watermark that covers every workspace.
const FleetWatermark = ""

// RollupSettledKinds are the kinds the usage rollup writes through coverage
// streams. Each workspace's watermark of one of them is the start of its
// oldest hole of that kind, or the end of the pass's last window.
var RollupSettledKinds = []string{
	UsageKindInstanceSeconds, UsageKindCronInstanceSeconds, UsageKindBuildSeconds,
	UsageKindEgressBytes, UsageKindStorageGBSeconds, UsageKindStorageCapacityGBSeconds,
}

// FleetSettledKinds are the kinds whose meter runs behind one fleet cursor:
// one watermark each, under FleetWatermark.
var FleetSettledKinds = []string{UsageKindDiskGBSeconds, UsageKindCustomDomainSeconds}

// WatermarkedKinds are the kinds a watermark settles: RollupSettledKinds and
// FleetSettledKinds.
var WatermarkedKinds = slices.Concat(RollupSettledKinds, FleetSettledKinds)

// AllowanceKinds are the meters a plan includes some of a month, whose billed
// quantity UsageBefore freezes against the month's earlier rows.
var AllowanceKinds = []string{UsageKindBuildSeconds, UsageKindEgressBytes}

// neverRewrittenKinds are the kinds whose rows are final when they are written.
var neverRewrittenKinds = []string{UsageKindCronMinimumMicroUSD, UsageKindPlanFeeMicroUSD, UsageKindPlanFeeWaivedMicroUSD}

// InsertFinalUsageRows writes rows of neverRewrittenKinds in one transaction. A
// row that exists is left alone: it may already be on its way to Stripe.
func (s *PGStore) InsertFinalUsageRows(ctx context.Context, rows []HourlyRow) error {
	return s.withTx(ctx, func(tx pgx.Tx) error {
		for _, row := range rows {
			if !slices.Contains(neverRewrittenKinds, row.Kind) {
				return fmt.Errorf("%w: a later pass may rewrite a %s row", ErrInvalid, row.Kind)
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO usage_hourly (workspace_id, service_id, kind, tier, resource_kind, window_start, quantity)
				VALUES ($1, $2, $3, $4, $5, $6, $7)
				ON CONFLICT (resource_kind, service_id, kind, tier, window_start) DO NOTHING`,
				row.WorkspaceID, row.ServiceID, row.Kind, row.Tier, row.ResourceKind, row.WindowStart.UTC(), row.Quantity); err != nil {
				return err
			}
		}
		return nil
	})
}

// SettledKinds are the kinds with a settled predicate: the rollup's, the fleet
// cursors', the sandbox meters', the cron minimum and the plan fee. Every other
// kind waits for the ceiling.
func SettledKinds() []string {
	return slices.Concat(WatermarkedKinds, []string{
		UsageKindSandboxComputeSeconds, UsageKindSandboxMemoryGBSeconds, UsageKindSandboxCPUSeconds,
		UsageKindSandboxSnapshotGBSeconds,
	}, neverRewrittenKinds)
}

// ReplaceUsageSettledWatermarks makes marks the whole set of watermarks of
// kinds, in one transaction: a workspace and kind it leaves out has none, so
// its rows wait for the ceiling. The rollup replaces its kinds after each
// complete pass, so a workspace whose streams have all ended drops out rather
// than keeping a stale value.
func (s *PGStore) ReplaceUsageSettledWatermarks(ctx context.Context, kinds []string, marks []UsageSettledWatermark) error {
	workspaces := make([]string, len(marks))
	markKinds := make([]string, len(marks))
	befores := make([]time.Time, len(marks))
	for i, m := range marks {
		workspaces[i], markKinds[i], befores[i] = m.WorkspaceID, m.Kind, m.SettledBefore.UTC()
	}
	return s.withTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM usage_settled_watermarks WHERE kind = ANY($1)`, nonNil(kinds)); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO usage_settled_watermarks (workspace_id, kind, settled_before)
			SELECT * FROM unnest($1::text[], $2::text[], $3::timestamptz[])`,
			workspaces, markKinds, befores)
		return err
	})
}

// UsageSettledWatermarks reads every watermark.
func (s *PGStore) UsageSettledWatermarks(ctx context.Context) ([]UsageSettledWatermark, error) {
	rows, err := s.Pool.Query(ctx, `SELECT workspace_id, kind, settled_before FROM usage_settled_watermarks`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (UsageSettledWatermark, error) {
		var m UsageSettledWatermark
		err := row.Scan(&m.WorkspaceID, &m.Kind, &m.SettledBefore)
		m.SettledBefore = m.SettledBefore.UTC()
		return m, err
	})
}

// settledUsage is the SQL predicate "row alias's kind is settled for its
// hour": for a rollup or fleet kind its workspace's (or the fleet's) watermark
// is past the hour, for a sandbox kind its meter's state can no longer add to
// it. Any other kind, and a watermarked kind with no watermark yet, is never
// settled and waits for the ceiling, as does the egress of a workspace that has
// object storage. alias needs workspace_id, kind and window_start.
func settledUsage(alias string) string {
	return `(CASE
		WHEN ` + alias + `.kind = '` + UsageKindEgressBytes + `' AND EXISTS (
			SELECT 1 FROM object_buckets ob WHERE ob.workspace_id = ` + alias + `.workspace_id) THEN false
		WHEN ` + alias + `.kind IN (` + sqlList(WatermarkedKinds) + `) THEN EXISTS (
			SELECT 1 FROM usage_settled_watermarks usw
			WHERE usw.kind = ` + alias + `.kind
			  AND usw.workspace_id IN (` + alias + `.workspace_id, '` + FleetWatermark + `')
			  AND ` + alias + `.window_start < usw.settled_before)
		WHEN ` + alias + `.kind IN (` + sqlList(neverRewrittenKinds) + `) THEN true
		WHEN ` + alias + `.kind IN ('` + UsageKindSandboxComputeSeconds + `', '` + UsageKindSandboxMemoryGBSeconds + `') THEN ` + sandboxMeterSettled(alias) + `
		WHEN ` + alias + `.kind = '` + UsageKindSandboxCPUSeconds + `' THEN ` + sandboxCPUSettled(alias) + `
		WHEN ` + alias + `.kind = '` + UsageKindSandboxSnapshotGBSeconds + `' THEN ` + sandboxStorageSettled(alias) + `
		ELSE false
		END)`
}

// sqlList is kinds as a list of SQL string literals.
func sqlList(kinds []string) string {
	return `'` + strings.Join(kinds, `', '`) + `'`
}

// sandboxMeterSettled holds for an hour of the sandbox compute and memory
// meters once no sandbox of the workspace that is running was last observed
// before the hour ended: those meters accrue a running interval when the next
// sample arrives (ObserveSandboxMeter), so a running sandbox seen last inside
// the hour can still add to it. The phase is tested twice so the planner can
// match sandbox_meter_states_active_idx's predicate.
func sandboxMeterSettled(alias string) string {
	return `NOT EXISTS (
			SELECT 1 FROM sandbox_meter_states sms
			WHERE sms.workspace_id = ` + alias + `.workspace_id
			  AND sms.phase <> 'terminated' AND sms.phase = 'running'
			  AND sms.observed_at < ` + alias + `.window_start + interval '1 hour')`
}

// sandboxCPUSettled holds for an hour of the used-CPU meter once every running
// interval of the workspace that overlaps it is settled or read through the
// hour's end (or its own end, if earlier): the meter adds each window it reads
// to the window's hour (AccrueSandboxCPUWindow). A window it defers waits, so
// an hour it cannot read waits for the ceiling. Served by
// sandbox_running_intervals_unsettled_idx.
func sandboxCPUSettled(alias string) string {
	return `NOT EXISTS (
			SELECT 1 FROM sandbox_running_intervals sri
			WHERE sri.workspace_id = ` + alias + `.workspace_id AND NOT sri.cpu_settled
			  AND sri.started_at < ` + alias + `.window_start + interval '1 hour'
			  AND (sri.ended_at IS NULL OR sri.ended_at > ` + alias + `.window_start)
			  AND sri.cpu_metered_through < LEAST(` + alias + `.window_start + interval '1 hour', COALESCE(sri.ended_at, 'infinity')))`
}

// sandboxStorageSettled holds for an hour of the snapshot storage meter once
// every sized object of the workspace retained during the hour has accrued
// through the hour's end (or its own end, if earlier), and no object retained
// now is still unsized: its accrual starts from when it opened once it is
// sized (accrueSandboxStorageTx).
func sandboxStorageSettled(alias string) string {
	return `NOT EXISTS (
			SELECT 1 FROM sandbox_storage_objects sso
			WHERE sso.workspace_id = ` + alias + `.workspace_id
			  AND sso.started_at < ` + alias + `.window_start + interval '1 hour'
			  AND ((sso.bytes IS NULL AND sso.ended_at IS NULL)
			    OR (sso.bytes IS NOT NULL AND (sso.ended_at IS NULL OR sso.ended_at > ` + alias + `.window_start)
			        AND sso.accrued_through < LEAST(` + alias + `.window_start + interval '1 hour', COALESCE(sso.ended_at, 'infinity')))))`
}

// SettledStamp is one row MarkSettledUsage stamped: its kind, and whether a
// later row of its workspace's allowance meter in the month had settled before
// it existed (LateBehind), which would have made that row's billed quantity
// leave it out had settled export sent the later row then.
type SettledStamp struct {
	Kind       string
	LateBehind bool
}

// MarkSettledUsage is settled export's shadow (BEX_STRIPE_EXPORT_SETTLED=shadow):
// it stamps each pending row whose window starts in [from, before), whose kind
// is not held and that has become settled with now and its quantity then, so
// the export at the ceiling can compare what settled export would have sent.
// The caller passes from at or after the ceiling, so a row the ceiling ships
// is never stamped.
func (s *PGStore) MarkSettledUsage(ctx context.Context, from, before time.Time, holdKinds []string, now time.Time) ([]SettledStamp, error) {
	rows, err := s.Pool.Query(ctx, `
		UPDATE usage_hourly u SET settled_at = $3, settled_quantity = u.quantity
		WHERE u.billing_export_state = 'pending' AND u.billing_export_attempted_at IS NULL
		  AND u.settled_at IS NULL
		  AND u.window_start >= $1 AND u.window_start < $2
		  AND NOT (u.kind = ANY($4))
		  AND `+settledUsage("u")+`
		RETURNING u.kind, (u.quantity > 0 AND CASE u.kind`+settledLaterCases+`
			ELSE false END)`,
		from.UTC(), before.UTC(), now.UTC(), nonNil(holdKinds))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (SettledStamp, error) {
		var st SettledStamp
		err := row.Scan(&st.Kind, &st.LateBehind)
		return st, err
	})
}

// settledLaterCases is one CASE arm per allowance meter, each testing
// settledLater for its own kind.
var settledLaterCases = func() string {
	var arms string
	for _, kind := range AllowanceKinds {
		arms += `
			WHEN '` + kind + `' THEN ` + settledLater("u", kind)
	}
	return arms
}()

// settledLater is "a row of kind in alias's workspace and month that sorts
// after alias in UsageBefore's order had already settled": the statement's
// own stamps are not visible to it, so it sees only earlier passes'. The kind
// is a literal so the allowance meter's partial index serves it.
func settledLater(alias, kind string) string {
	return `EXISTS (
			SELECT 1 FROM usage_hourly l
			WHERE l.workspace_id = ` + alias + `.workspace_id AND l.kind = '` + kind + `' AND l.quantity > 0
			  AND l.settled_at IS NOT NULL
			  AND (l.window_start, l.resource_kind, l.service_id) > (` + alias + `.window_start, ` + alias + `.resource_kind, ` + alias + `.service_id)
			  AND l.window_start < (date_trunc('month', ` + alias + `.window_start AT TIME ZONE 'UTC') + interval '1 month') AT TIME ZONE 'UTC')`
}
