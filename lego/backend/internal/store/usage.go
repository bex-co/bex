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
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// UsageKind names the metering dimensions.
const (
	UsageKindInstanceSeconds = "instance_seconds"
	// UsageKindCronInstanceSeconds is a cron job's active run time from
	// pricing.yaml cronJob.billedFrom (w4/m715), priced at Render's per-minute
	// cron price × 0.70 (over Render's 30-day month) rather than the 730-hour
	// compute rate. Pre-cutover cron hours remain on UsageKindInstanceSeconds.
	UsageKindCronInstanceSeconds = "cron_instance_seconds"
	// UsageKindEgressBytes is a workspace's outbound bandwidth: what its
	// services, public databases and Key Value stores sent, and what its object
	// storage downloads sent (ResourceKindObjectStorage, ADR112 D8).
	UsageKindEgressBytes  = "egress_bytes"
	UsageKindBuildSeconds = "build_seconds"
	// UsageKindStorageGBSeconds is the average USED datastore volume size in
	// decimal GB multiplied by window seconds, for Postgres and Key Value. It
	// is billed before PGStore.StorageCapacityBilledFrom and, from it, a
	// reading shown at $0 (storageShown, w4/m713).
	UsageKindStorageGBSeconds = "storage_gb_seconds"
	// UsageKindStorageCapacityGBSeconds is a Postgres database's PROVISIONED
	// storage capacity in the product's GB (its volumes' requested bytes ÷
	// 2^30, since the operator provisions "<storageGB>Gi") multiplied by the
	// seconds each was held, summed over the primary, an HA standby and every
	// read replica: Render bills "Storage capacity for Render Postgres
	// databases", each instance alike (render.com/docs/faq, w4/m713). A Key
	// Value has none: Render has no Key Value storage rate. Billed from
	// PGStore.StorageCapacityBilledFrom, shown at $0 before it.
	UsageKindStorageCapacityGBSeconds = "storage_capacity_gb_seconds"
	// UsageKindSandboxComputeSeconds is measured in milli-vCPU-equivalent
	// seconds. Memory is folded into the weight at the AgentCore reference
	// ratio ($0.00945/GB-hour ÷ $0.0895/vCPU-hour); see ADR047 D6.
	UsageKindSandboxComputeSeconds = "sandbox_compute_seconds"
	// UsageKindSandboxMemoryGBSeconds is a sandbox's ALLOCATED memory in GiB
	// multiplied by the seconds it ran: the memory half of Render's billing
	// model, split out of the weighted meter above (w22/m313, ADR104 D8). Rows
	// before PGStore.SandboxUsageBilledFrom were recorded beside
	// sandbox_compute_seconds, which already charged for the memory, and are
	// shown and never billed; from that instant a sandbox billed on use writes
	// this kind instead of the weighted one, and it is billed (w22/m314), as
	// an agent session's does from PGStore.AgentSandboxUsageBilledFrom
	// (w6/m566).
	UsageKindSandboxMemoryGBSeconds = "sandbox_memory_gb_seconds"
	// UsageKindSandboxCPUSeconds is the CPU-seconds a sandbox's pod used while
	// the sandbox ran, read from Prometheus per running interval: the CPU half
	// of Render's billing model (w22/m314, ADR104 D8, ADR023 § Sandbox CPU
	// billed on use). Like the memory kind it is shown and not billed before
	// PGStore.SandboxUsageBilledFrom, nor for an agent session's sandbox before
	// PGStore.AgentSandboxUsageBilledFrom, whose rows of both kinds are marked
	// unbilled until then (w6/m566).
	UsageKindSandboxCPUSeconds = "sandbox_cpu_seconds"
	// UsageKindSandboxSnapshotGBSeconds is a suspended sandbox's retained image
	// in decimal GB multiplied by the seconds it is retained: Render's snapshot
	// storage (w22/m313, ADR023 § Sandbox snapshot storage).
	UsageKindSandboxSnapshotGBSeconds = "sandbox_snapshot_gb_seconds"
	// The three object storage readings (ADR112 D8). They are recorded and
	// never exported to Stripe (billing.stripeMeterEvent skips them), because
	// Render has published no object storage price. Their rows carry
	// ResourceKindObjectStorage and the workspace id as service_id. GB-seconds
	// are decimal GB multiplied by the seconds the objects were stored, accrued
	// by the hourly sweep; the ingress reading counts the bytes put into object
	// storage. The egress reading is what the S3 surface's monthly budget is
	// judged by; downloads are billed as UsageKindEgressBytes, and the usage
	// read shows this one only for hours before that began.
	UsageKindObjectStorageGBSeconds    = "object_storage_gb_seconds"
	UsageKindObjectStorageIngressBytes = "object_storage_ingress_bytes"
	UsageKindObjectStorageEgressBytes  = "object_storage_egress_bytes"
	// UsageKindDiskGBSeconds is a service disk's PROVISIONED capacity in GB
	// multiplied by the seconds it was provisioned for — deliberately a
	// different dimension from UsageKindStorageGBSeconds, which averages USED
	// bytes on a datastore volume. Disks bill on what was reserved, running or
	// not, because that is what Render charges for and what Hetzner charges
	// bex for; see docs/ADR082-persistent-disks.md D8/D9.
	UsageKindDiskGBSeconds = "disk_gb_seconds"
	// UsageKindCustomDomainSeconds is each verified custom domain above the
	// workspace plan's included count (core.IncludedCustomDomains) multiplied
	// by the seconds it was verified in the hour: Render's "2 included then
	// $0.25/domain/month" (w7/m429, docs/ADR030 §16). Its rows carry
	// ResourceKindCustomDomains and the workspace id as service_id.
	UsageKindCustomDomainSeconds = "custom_domain_seconds"
	// UsageKindCronMinimumMicroUSD is what a cron job active in a calendar
	// month owes on top of its runs to reach the cron job minimum (Render's
	// "$1 per cron job service" × 0.70, w9/m448, docs/ADR030), in micro-USD.
	// One row per cron job and month, written once the month's run time is
	// final, in the month's last hour; ResourceKindService, the cron job's id.
	UsageKindCronMinimumMicroUSD = "cron_minimum_microusd"
	// UsageKindPlanFeeMicroUSD is a workspace plan's monthly fee for a calendar
	// month (w4/m689, docs/ADR030 §2), in whole cents as micro-USD, and
	// UsageKindPlanFeeWaivedMicroUSD is what of it a month with no services and
	// no activity is not charged (§19): a positive quantity billed as a negative
	// amount. Tier is the plan; ResourceKindWorkspacePlan, the workspace id as
	// service_id. Written once the month is over, in its last hour, or for the
	// month so far when the workspace's balance is settled.
	UsageKindPlanFeeMicroUSD       = "plan_fee_microusd"
	UsageKindPlanFeeWaivedMicroUSD = "plan_fee_waived_microusd"
)

// Usage source-health vocabulary. Keep this closed and presentation-safe: the
// values are returned to clients when a current-month total is partial, so
// they must never contain provider errors, metric selectors, or tenant data.
const (
	UsageSourceInstance  = "instance"
	UsageSourceBuild     = "build"
	UsageSourceStorage   = "storage"
	UsageSourceHTTP      = "http"
	UsageSourceWebSocket = "websocket"
	UsageSourceDirect    = "direct"
	UsageSourcePostgres  = "postgres"
	UsageSourceKeyValue  = "key_value"
	// UsageSourceSandbox is response-only for now: sandbox compute uses its
	// own durable lifecycle cursor rather than usage.Service's hourly source
	// observations, so any current-month sandbox total conservatively degrades
	// otherwise-known workspace coverage.
	UsageSourceSandbox = "sandbox"
	// UsageSourceDisk covers the provisioned-disk meter. Unlike every source
	// above it, it reads the control-plane's own disk lifecycle rows rather
	// than the cluster, so it is the one source that stays healthy while
	// Prometheus or the app cluster is unreachable.
	UsageSourceDisk = "disk"

	UsageSourceHealthy     = "healthy"
	UsageSourceDegraded    = "degraded"
	UsageSourceUnavailable = "unavailable"
)

// NormalizeResourceKind preserves the pre-resource-kind behavior for callers
// that omit the field. Persisted rows always carry an explicit kind.
func NormalizeResourceKind(kind string) string {
	if kind == "" {
		return ResourceKindService
	}
	return kind
}

// ResourceKind identifies what type of resource a usage row belongs to.
// "service" is the default (App CRs); "postgres" and "key_value" are the
// managed-datastore kinds added in w8/m5.
const (
	ResourceKindService  = "service"   // App (web/worker/cron/static)
	ResourceKindPostgres = "postgres"  // Database CR → CNPG Cluster
	ResourceKindKeyValue = "key_value" // KeyValue CR → Valkey StatefulSet
	ResourceKindSandbox  = "sandbox"   // hosted OpenSandbox execution environment
	// ResourceKindObjectStorage is a workspace's object storage (ADR112): one
	// resource per workspace, service_id the workspace id (`tea-…`).
	ResourceKindObjectStorage = "object_storage"
	// ResourceKindCustomDomains is a workspace's custom domains beyond its
	// plan's included count (w7/m429): one resource per workspace, service_id
	// the workspace id (`tea-…`).
	ResourceKindCustomDomains = "custom_domains"
	// ResourceKindWorkspacePlan is a workspace's plan (w4/m689), which its
	// monthly fee is charged for: one resource per workspace, service_id the
	// workspace id (`tea-…`).
	ResourceKindWorkspacePlan = "workspace_plan"
)

// HourlyRow is one window of usage for one resource + meter kind.
type HourlyRow struct {
	WorkspaceID  string
	ServiceID    string
	Kind         string
	Tier         string    // non-empty only for instance_seconds
	ResourceKind string    // ResourceKindService / ResourceKindPostgres / ResourceKindKeyValue
	WindowStart  time.Time // truncated to the hour (UTC)
	Quantity     int64
	// SourceHealth is durable evidence for this exact window. nil means the
	// caller has no modern coverage evidence (not healthy by default).
	SourceHealth []UsageSourceObservation
	// BilledQuantity is the part of Quantity a first billing-export attempt
	// froze (usage_hourly.billing_export_quantity, w6/m308); the outbox read
	// returns it so a retry sends that same value. nil: none frozen yet.
	BilledQuantity *int64
	// Unbilled is usage_hourly.unbilled, which the outbox read returns: a row
	// shown and never charged, such as an agent session's sandbox's CPU and
	// memory (w6/m566). The export stamps it emitted without sending it.
	Unbilled bool
	// AttackHour, which the outbox read returns, says a live attack window
	// covers this egress_bytes hour (w4/m709): it bills 0.
	AttackHour bool
	// SettledQuantity, which the outbox read returns, is the quantity the row
	// had when settled export's shadow first found it settled
	// (usage_hourly.settled_quantity, w2/m1204); nil when it never did.
	SettledQuantity *int64
}

// UsageSourceObservation is one source's accounting health for an hourly
// usage row. ExpectedFrom is the earliest hour the resource was expected to
// contribute; it prevents a mid-month migration from blessing legacy gaps.
type UsageSourceObservation struct {
	Source       string
	State        string
	ExpectedFrom time.Time
}

// UsageSourceRecord persists health when no usage row can be written (for
// example a transport error). It makes partial evidence explicit instead of
// relying on a missing row, which remains unknown/legacy.
type UsageSourceRecord struct {
	WorkspaceID  string
	ResourceKind string
	ServiceID    string
	Kind         string
	WindowStart  time.Time
	UsageSourceObservation
}

// UsageResourceRef is the current collector inventory. Reconciliation closes
// streams for deleted resources so they do not hold the common watermark back
// forever; their historical health rows remain intact.
type UsageResourceRef struct {
	ResourceKind string `json:"resourceKind"`
	ServiceID    string `json:"serviceId"`
}

// UsageCoverage is the store's current-month evidence aggregate.
type UsageCoverage struct {
	Known           bool
	Complete        bool
	Through         time.Time
	DegradedSources []string
}

// UsageSummaryRow is one resource/meter-kind/tier aggregate as returned by
// UsageMonthToDate — the raw numbers m2's core verb formats for adapters.
type UsageSummaryRow struct {
	ServiceID    string
	Kind         string
	Tier         string // non-empty only for instance_seconds
	ResourceKind string // ResourceKindService / ResourceKindPostgres / ResourceKindKeyValue
	Total        int64
	// Unbilled marks sandbox CPU and memory recorded before
	// PGStore.SandboxUsageBilledFrom, or for an agent session's sandbox before
	// PGStore.AgentSandboxUsageBilledFrom (usage_hourly.unbilled, w6/m566):
	// shown, never charged, because the
	// weighted compute meter billed those hours (w22/m314). Such usage is a
	// row of its own beside the billed one of the same kind. It also marks the
	// datastore storage reading that is not the billed one at the row's hour
	// (storageShown, w4/m713).
	Unbilled bool
}

// UsageCompaction reports what one CompactUsage pass did — the operational
// summary the compaction loop logs.
type UsageCompaction struct {
	Months     int64 // distinct calendar months compacted
	HourlyRows int64 // usage_hourly rows purged
}

// UpsertUsageHourly writes one window row, creating it or updating the
// quantity to the new value if the
// (resource_kind, service_id, kind, tier, window_start) key already exists.
// The ON CONFLICT … DO UPDATE makes the rollup loop idempotent.
func (s *PGStore) UpsertUsageHourly(ctx context.Context, row HourlyRow) error {
	return s.UpsertUsageRows(ctx, []HourlyRow{row})
}

// UpsertUsageRows commits rows sharing a cursor together with their source
// health. Unlike UpsertUsageWindow it leaves other services' streams open.
func (s *PGStore) UpsertUsageRows(ctx context.Context, rows []HourlyRow) error {
	return s.withTx(ctx, func(tx pgx.Tx) error {
		return upsertUsageRows(ctx, tx, rows)
	})
}

// UpsertUsageWindow writes one meter's whole window: every service row with
// its source health, then the end of each open kind/source stream of a
// service it wrote no row for (closeIdleUsageSourceStreams). It is one
// transaction, so a pass cut off mid-window (a rollout, a failed upsert)
// commits none of it. The disk meter needs that because it resumes after its
// newest row (LatestDiskUsageWindow): rows committed one by one let the
// next pass skip the services a cut-off pass had not reached, unbilled for
// good (w6/132).
func (s *PGStore) UpsertUsageWindow(ctx context.Context, kind, source string, window time.Time, rows []HourlyRow) error {
	window = window.UTC().Truncate(time.Hour)
	active := make([]string, 0, len(rows))
	for _, row := range rows {
		if row.Kind != kind || NormalizeResourceKind(row.ResourceKind) != ResourceKindService || !row.WindowStart.Equal(window) {
			return fmt.Errorf("%w: %s row for %s at %s outside the %s window %s",
				ErrInvalid, row.Kind, row.ServiceID, row.WindowStart.UTC().Format(time.RFC3339), kind, window.Format(time.RFC3339))
		}
		active = append(active, row.ServiceID)
	}
	return s.withTx(ctx, func(tx pgx.Tx) error {
		if err := upsertUsageRows(ctx, tx, rows); err != nil {
			return err
		}
		return closeIdleUsageSourceStreams(ctx, tx, kind, source, active, window)
	})
}

type usageSourceExecer interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

func upsertUsageRows(ctx context.Context, exec usageSourceExecer, rows []HourlyRow) error {
	for _, row := range rows {
		if err := upsertUsageHourly(ctx, exec, row); err != nil {
			return err
		}
	}
	return nil
}

// upsertUsageHourly is UpsertUsageHourly inside the caller's transaction.
func upsertUsageHourly(ctx context.Context, exec usageSourceExecer, row HourlyRow) error {
	rk := NormalizeResourceKind(row.ResourceKind)
	tag, err := exec.Exec(ctx, `
		INSERT INTO usage_hourly (workspace_id, service_id, kind, tier, resource_kind, window_start, quantity)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (resource_kind, service_id, kind, tier, window_start)
		DO UPDATE SET quantity = EXCLUDED.quantity
		WHERE `+usageRowOpenSQL,
		row.WorkspaceID, row.ServiceID, row.Kind, row.Tier, rk, row.WindowStart, row.Quantity)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		// The row was attempted or emitted: leave it as Stripe saw it. A rewrite
		// that would not have changed it (a re-meter of the same hour) is no
		// breach, so only a differing quantity is counted.
		var exported int64
		if err := exec.QueryRow(ctx, `
			SELECT quantity FROM usage_hourly
			WHERE resource_kind = $1 AND service_id = $2 AND kind = $3 AND tier = $4 AND window_start = $5`,
			rk, row.ServiceID, row.Kind, row.Tier, row.WindowStart).Scan(&exported); err != nil {
			return err
		}
		if exported != row.Quantity {
			countUsageWriteAfterExport(row.Kind, usageWriteRefused, rk, row.WindowStart)
		}
	}
	for _, observation := range row.SourceHealth {
		if err := upsertUsageSourceObservation(ctx, exec, UsageSourceRecord{
			WorkspaceID: row.WorkspaceID, ResourceKind: rk, ServiceID: row.ServiceID,
			Kind: row.Kind, WindowStart: row.WindowStart, UsageSourceObservation: observation,
		}); err != nil {
			return err
		}
	}
	return nil
}

func upsertUsageSourceObservation(ctx context.Context, exec usageSourceExecer, record UsageSourceRecord) error {
	if !validUsageSource(record.Source) || !validUsageSourceState(record.State) {
		return fmt.Errorf("invalid usage source health")
	}
	rk := NormalizeResourceKind(record.ResourceKind)
	expectedFrom := record.ExpectedFrom.UTC().Truncate(time.Hour)
	if expectedFrom.IsZero() {
		expectedFrom = record.WindowStart.UTC().Truncate(time.Hour)
	}
	if _, err := exec.Exec(ctx, `
		INSERT INTO usage_source_streams
			(workspace_id, resource_kind, service_id, kind, source, expected_from, expected_through)
		VALUES ($1, $2, $3, $4, $5, $6, NULL)
		ON CONFLICT (resource_kind, service_id, kind, source) DO UPDATE
		SET workspace_id = EXCLUDED.workspace_id,
		    expected_from = CASE
		        WHEN usage_source_streams.kind = $7
		         AND usage_source_streams.expected_through IS NOT NULL
		         AND usage_source_streams.expected_through < EXCLUDED.expected_from
		        THEN EXCLUDED.expected_from
		        ELSE LEAST(usage_source_streams.expected_from, EXCLUDED.expected_from)
		    END,
		    expected_through = NULL`,
		record.WorkspaceID, rk, record.ServiceID, record.Kind, record.Source, expectedFrom,
		// A disk re-added after its stream closed expects rows from its new
		// first window, not across the hours it had no disk (w4/575).
		UsageKindDiskGBSeconds); err != nil {
		return err
	}
	if record.Kind == UsageKindCronInstanceSeconds {
		// Once a cron job switches to cron_instance_seconds at expectedFrom
		// (pricing.yaml cronJob.billedFrom, w4/m715), close any pre-cutover
		// instance_seconds stream for the same service at that boundary so
		// post-cutover hours are not flagged as unmetered instance_seconds holes.
		if _, err := exec.Exec(ctx, `
			UPDATE usage_source_streams
			SET expected_through = LEAST(COALESCE(expected_through, $4), $4)
			WHERE resource_kind = $1 AND service_id = $2 AND kind = $3 AND source = $5
			  AND expected_from < $4`,
			rk, record.ServiceID, UsageKindInstanceSeconds, expectedFrom, record.Source); err != nil {
			return err
		}
	}
	_, err := exec.Exec(ctx, `
		INSERT INTO usage_source_health
			(workspace_id, resource_kind, service_id, kind, source, window_start, state)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (resource_kind, service_id, kind, source, window_start) DO UPDATE
		SET workspace_id = EXCLUDED.workspace_id, state = EXCLUDED.state`,
		record.WorkspaceID, rk, record.ServiceID, record.Kind, record.Source,
		record.WindowStart.UTC().Truncate(time.Hour), record.State)
	return err
}

var usageStreamSources = [...]string{
	UsageSourceInstance, UsageSourceBuild, UsageSourceStorage, UsageSourceHTTP,
	UsageSourceWebSocket, UsageSourceDirect, UsageSourcePostgres, UsageSourceKeyValue,
	UsageSourceDisk,
}

// UsageStreamSources are the sources coverage streams are kept for: every
// source but the response-only sandbox.
func UsageStreamSources() []string { return slices.Clone(usageStreamSources[:]) }

func validUsageSource(source string) bool {
	return slices.Contains(usageStreamSources[:], source)
}

func validUsageSourceState(state string) bool {
	return state == UsageSourceHealthy || state == UsageSourceDegraded || state == UsageSourceUnavailable
}

// RecordUsageSourceHealth records an explicit degraded/unavailable attempt
// when no usage row can be committed. A later retry overwrites the state for
// the same source-window and reopens a stream closed by inventory reconciliation.
func (s *PGStore) RecordUsageSourceHealth(ctx context.Context, records []UsageSourceRecord) error {
	if len(records) == 0 {
		return nil
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, record := range records {
		if err := upsertUsageSourceObservation(ctx, tx, record); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// ReconcileUsageSourceStreams closes open streams whose resource has left the
// collector inventory. The observed health rows are retained for the rest of
// the month; only the stream's expected range becomes finite.
func (s *PGStore) ReconcileUsageSourceStreams(ctx context.Context, active []UsageResourceRef, through time.Time) error {
	encoded, err := json.Marshal(active)
	if err != nil {
		return err
	}
	_, err = s.Pool.Exec(ctx, `
		UPDATE usage_source_streams AS stream
		SET expected_through = $2
		WHERE expected_through IS NULL
		  AND NOT EXISTS (
			SELECT 1
			FROM jsonb_to_recordset($1::jsonb) AS active("resourceKind" text, "serviceId" text)
			WHERE active."resourceKind" = stream.resource_kind
			  AND active."serviceId" = stream.service_id
		  )`, string(encoded), through.UTC().Truncate(time.Hour))
	return err
}

// CloseUsageSourceStreams ends one resource's coverage streams at through. A
// deleted resource's last health write reopens its streams, and the inventory
// reconcile would close them at the current boundary rather than its deletion
// hour, leaving phantom gaps after a catch-up (w4/m173).
func (s *PGStore) CloseUsageSourceStreams(ctx context.Context, ref UsageResourceRef, through time.Time) error {
	_, err := s.Pool.Exec(ctx,
		// LEAST: a stream that already ended earlier (a disk deleted before its
		// App, its stream closed by the disk meter's UpsertUsageWindow) keeps
		// that end, rather than being stretched to the deletion hour it has no
		// rows for.
		`UPDATE usage_source_streams SET expected_through = LEAST(COALESCE(expected_through, $3), $3) WHERE resource_kind = $1 AND service_id = $2`,
		NormalizeResourceKind(ref.ResourceKind), ref.ServiceID, through.UTC().Truncate(time.Hour))
	return err
}

// CloseUsageSourceStreamsAtLastReading ends each of one resource's coverage
// streams an hour after its last metered (healthy or degraded) window, or at
// its expected start with none. A deleted App whose pod identity a same-name
// App took over owes nothing past its own last reading, because that App bills
// those pods, so its streams must not keep expecting hours no meter will write
// for it (w6/m334).
func (s *PGStore) CloseUsageSourceStreamsAtLastReading(ctx context.Context, ref UsageResourceRef) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE usage_source_streams AS stream
		SET expected_through = COALESCE((
			SELECT max(health.window_start) + interval '1 hour'
			FROM usage_source_health AS health
			WHERE health.resource_kind = stream.resource_kind
			  AND health.service_id = stream.service_id
			  AND health.kind = stream.kind
			  AND health.source = stream.source
			  AND health.state IN ($3, $4)
		), stream.expected_from)
		WHERE stream.resource_kind = $1 AND stream.service_id = $2`,
		NormalizeResourceKind(ref.ResourceKind), ref.ServiceID, UsageSourceHealthy, UsageSourceDegraded)
	return err
}

// closeIdleUsageSourceStreams ends every open service stream of kind and
// source whose service is not in active, an hour after its last observed
// window before through (or at through, with none). A meter that writes no
// row for a resource that no longer exists — a disk deleted from a live
// service (w4/575) — would otherwise leave its stream expecting rows, which
// reads as a degraded source once the catch-up window has passed. A later row
// reopens the stream from that row's window.
func closeIdleUsageSourceStreams(ctx context.Context, exec usageSourceExecer, kind, source string, active []string, through time.Time) error {
	if active == nil {
		active = []string{}
	}
	through = through.UTC().Truncate(time.Hour)
	_, err := exec.Exec(ctx, `
		UPDATE usage_source_streams AS stream
		SET expected_through = GREATEST(stream.expected_from, COALESCE((
			SELECT MAX(health.window_start) + interval '1 hour'
			FROM usage_source_health AS health
			WHERE health.resource_kind = stream.resource_kind
			  AND health.service_id = stream.service_id
			  AND health.kind = stream.kind
			  AND health.source = stream.source
			  AND health.window_start < $4
		), $4))
		WHERE stream.resource_kind = $1 AND stream.kind = $2 AND stream.source = $3
		  AND stream.expected_through IS NULL AND stream.expected_from <= $4
		  AND NOT (stream.service_id = ANY($5))`,
		ResourceKindService, kind, source, through, active)
	return err
}

type usageCoverageStream struct {
	WorkspaceID     string
	ResourceKind    string
	ServiceID       string
	Kind            string
	Source          string
	ExpectedFrom    time.Time
	ExpectedThrough *time.Time
	Windows         map[time.Time]string
}

// CurrentUsageCoverage aggregates only explicit source-health evidence. It
// intentionally cannot infer health from legacy usage rows or monthly totals.
func (s *PGStore) CurrentUsageCoverage(ctx context.Context, workspaceID string, now time.Time) (UsageCoverage, error) {
	now = now.UTC()
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	latestClosed := now.Truncate(time.Hour)
	streamByKey, streamOrder, err := s.usageCoverageStreams(ctx, monthStart, latestClosed, workspaceID)
	if err != nil {
		return UsageCoverage{}, err
	}
	// A deletion older than this ended its streams before the settled edge,
	// so its holes are passed already.
	retired, err := s.ListRetiredUsageResources(ctx, usageSettledBefore(latestClosed).Add(-time.Hour))
	if err != nil {
		return UsageCoverage{}, err
	}
	var sandboxTotals bool
	if err := s.Pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM usage_hourly
			WHERE workspace_id = $1 AND resource_kind = 'sandbox'
			  AND window_start >= $2 AND window_start < $3
		)`, workspaceID, monthStart, latestClosed).Scan(&sandboxTotals); err != nil {
		return UsageCoverage{}, err
	}
	return aggregateUsageCoverage(streamByKey, streamOrder, monthStart, latestClosed, sandboxTotals, RetiredUsageDebtsOf(retired)), nil
}

// The coverage reads take the streams and their health windows in two
// statements of one table each, and join them in Go by the stream's key. As
// one SQL join, the plan rested on usage_source_health's statistics, which on
// bex-db lag the newest hours by days: the planner expected one window in the
// unmetered-hour gauge's 49 hours, compared every stream with every window
// there, and took 670 ms a call. A churning workspace's month read every
// workspace's windows, or looked up each of its thousands of streams' windows
// one by one (w22/107). Neither statement has an ORDER BY: a stream's windows
// go into a map, and only the streams are sorted, in Go.

// fleetUsageCoverageStreamsSQL selects every workspace's coverage streams
// expected anywhere in [$1, $2).
const fleetUsageCoverageStreamsSQL = `
		SELECT workspace_id, resource_kind, service_id, kind, source, expected_from, expected_through
		FROM usage_source_streams
		WHERE expected_from < $2
		  AND (expected_through IS NULL OR expected_through > $1)`

// workspaceUsageCoverageStreamsSQL is fleetUsageCoverageStreamsSQL for one
// workspace ($3), which it can read through
// usage_source_streams_workspace_idx under either plan kind: the workspace
// filter is not an empty-means-every-workspace parameter, which a generic
// plan could not resolve.
const workspaceUsageCoverageStreamsSQL = fleetUsageCoverageStreamsSQL + `
		  AND workspace_id = $3`

// fleetUsageCoverageHealthSQL selects every workspace's health windows in
// [$1, $2), through usage_source_health_window_idx.
const fleetUsageCoverageHealthSQL = `
		SELECT resource_kind, service_id, kind, source, window_start, state
		FROM usage_source_health
		WHERE window_start >= $1 AND window_start < $2`

// workspaceUsageCoverageHealthSQL is fleetUsageCoverageHealthSQL for one
// workspace ($3), through usage_source_health_workspace_window_idx. A window
// is written with its stream's workspace (upsertUsageSourceObservation), so
// these are the windows of that workspace's streams.
const workspaceUsageCoverageHealthSQL = fleetUsageCoverageHealthSQL + `
		  AND workspace_id = $3`

// usageCoverageStreams loads the coverage streams expected anywhere in
// [from, to) with their health windows in that range: one workspace's, or with
// workspaceID empty every workspace's. Streams come back in key order. Both
// reads see one snapshot, so a stream is never read without windows another
// writer already committed beside it.
func (s *PGStore) usageCoverageStreams(ctx context.Context, from, to time.Time, workspaceID string) (map[string]*usageCoverageStream, []string, error) {
	streamsSQL, healthSQL, args := fleetUsageCoverageStreamsSQL, fleetUsageCoverageHealthSQL, []any{from, to}
	if workspaceID != "" {
		streamsSQL, healthSQL = workspaceUsageCoverageStreamsSQL, workspaceUsageCoverageHealthSQL
		args = append(args, workspaceID)
	}
	key := func(resourceKind, serviceID, kind, source string) string {
		return resourceKind + "\x00" + serviceID + "\x00" + kind + "\x00" + source
	}
	streamByKey := map[string]*usageCoverageStream{}
	err := pgx.BeginTxFunc(ctx, s.Pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, streamsSQL, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			stream := &usageCoverageStream{Windows: map[time.Time]string{}}
			if err := rows.Scan(&stream.WorkspaceID, &stream.ResourceKind, &stream.ServiceID, &stream.Kind, &stream.Source,
				&stream.ExpectedFrom, &stream.ExpectedThrough); err != nil {
				return err
			}
			streamByKey[key(stream.ResourceKind, stream.ServiceID, stream.Kind, stream.Source)] = stream
		}
		if err := rows.Err(); err != nil {
			return err
		}
		rows, err = tx.Query(ctx, healthSQL, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var resourceKind, serviceID, kind, source, state string
			var window time.Time
			if err := rows.Scan(&resourceKind, &serviceID, &kind, &source, &window, &state); err != nil {
				return err
			}
			// A stream not expected in the range has no answer, so its
			// windows are passed over.
			if stream := streamByKey[key(resourceKind, serviceID, kind, source)]; stream != nil {
				stream.Windows[window.UTC().Truncate(time.Hour)] = state
			}
		}
		return rows.Err()
	})
	if err != nil {
		return nil, nil, err
	}
	return streamByKey, slices.Sorted(maps.Keys(streamByKey)), nil
}

// UsageHole is one coverage stream and its oldest hour still inside the
// catch-up window with no metered reading (no health row, or an unavailable
// one), Window zero when it has none.
type UsageHole struct {
	WorkspaceID  string
	ResourceKind string
	ServiceID    string
	Kind         string
	Source       string
	Window       time.Time
}

// UsageCoverageFrontiers returns every workspace's coverage streams expected
// inside the catch-up window, each with its oldest hole: the hour its coverage
// watermark stops at (evaluateStreamCoverage), zero for a stream metered
// through the last closed hour. Once a hole falls past usageSettledBefore it
// can never be metered and is skipped for good (w4/496), so its age is what an
// operator has to act on (w6/m334); whether a meter can still fill it is the
// caller's to judge. The streams without a hole matter too: a workspace and
// kind with only those is settled through the last closed hour (w2/m1204).
func (s *PGStore) UsageCoverageFrontiers(ctx context.Context, now time.Time) ([]UsageHole, error) {
	latestClosed := now.UTC().Truncate(time.Hour)
	settled := usageSettledBefore(latestClosed)
	streams, order, err := s.usageCoverageStreams(ctx, settled, latestClosed, "")
	if err != nil {
		return nil, err
	}
	frontiers := make([]UsageHole, 0, len(order))
	for _, key := range order {
		stream := streams[key]
		f := UsageHole{WorkspaceID: stream.WorkspaceID, ResourceKind: stream.ResourceKind,
			ServiceID: stream.ServiceID, Kind: stream.Kind, Source: stream.Source}
		// From settled on, the watermark stops at the first unmetered hour.
		if hole, target, _ := evaluateStreamCoverage(stream, settled, latestClosed, false); hole.Before(target) {
			f.Window = hole
		}
		frontiers = append(frontiers, f)
	}
	return frontiers, nil
}

// maxDegradedSources caps how many degraded source names a coverage answer
// names individually; the rest collapse into a trailing "other".
const maxDegradedSources = 7

// UsageCatchupWindow is how far back the usage rollup can still meter an hour
// (its restart catch-up and deleted-resource pass). An hour older than this
// with no metered row never gets one.
const UsageCatchupWindow = 48 * time.Hour

// usageSettledBefore is the start of the newest window no meter can still
// write once latestClosed has closed. The disk meter's floor sits one hour
// below the others' (catchUpDisksThrough counts back from the last closed
// window, not the next one), so the boundary takes that hour too.
func usageSettledBefore(latestClosed time.Time) time.Time {
	return latestClosed.Add(-UsageCatchupWindow - time.Hour)
}

// UsageSettledBefore is usageSettledBefore at the hour containing now: no
// meter writes an hour that started before it, so an export seal at or before
// it never overlaps the catch-up (w2/m1203).
func UsageSettledBefore(now time.Time) time.Time {
	return usageSettledBefore(now.UTC().Truncate(time.Hour))
}

// evaluateStreamCoverage walks one stream's expected window range and reports
// how far it is contiguously accounted for (observedThrough), how far it was
// expected to reach (target), and whether the stream is healthy: every window
// it has is healthy and no settled hole was passed.
//
// The watermark and the health scan are deliberately separate passes. The
// watermark stops at the first window that may still be metered but is not
// yet: no evidence, or an unavailable read, inside UsageCatchupWindow. A
// degraded window was metered — the reading was skipped or doubted, so it may
// undercount — and the watermark passes over it. So does a window older than
// UsageCatchupWindow with no metered row: it will never be metered (a deleted
// App's last egress hours, a missed rollup), an undercount like a skip, and
// the stream is reported degraded for it. Before w4/496 one degraded hour on
// November 1 read "complete only through 2026-11-01" all month. Degradation
// after an earlier gap is still useful diagnostic evidence and is not lost.
//
// unfillable says no meter will ever write this stream's missing hours
// (RetiredUsageDebts.Unfillable): its holes are passed at once, as settled
// ones are, rather than holding `through` back for the 48 h until they settle
// (w4/637).
func evaluateStreamCoverage(stream *usageCoverageStream, monthStart, latestClosed time.Time, unfillable bool) (observedThrough, target time.Time, healthy bool) {
	expectedStart := stream.ExpectedFrom.UTC().Truncate(time.Hour)
	if expectedStart.Before(monthStart) {
		expectedStart = monthStart
	}
	target = latestClosed
	if stream.ExpectedThrough != nil && stream.ExpectedThrough.Before(target) {
		target = stream.ExpectedThrough.UTC().Truncate(time.Hour)
	}
	settled := usageSettledBefore(latestClosed)
	healthy = true
	observedThrough = expectedStart
	for observedThrough.Before(target) {
		state, exists := stream.Windows[observedThrough]
		if !exists || (state != UsageSourceHealthy && state != UsageSourceDegraded) {
			if !unfillable && !observedThrough.Before(settled) {
				break
			}
			healthy = false // never metered: skipped for good
		}
		observedThrough = observedThrough.Add(time.Hour)
	}
	for _, state := range stream.Windows {
		if state != UsageSourceHealthy {
			healthy = false
			break
		}
	}
	return observedThrough, target, healthy
}

func aggregateUsageCoverage(streamByKey map[string]*usageCoverageStream, streamOrder []string, monthStart, latestClosed time.Time, sandboxTotals bool, debts RetiredUsageDebts) UsageCoverage {
	if len(streamOrder) == 0 {
		return UsageCoverage{}
	}
	coverage := UsageCoverage{Known: true, Complete: true, Through: latestClosed}
	degraded := map[string]struct{}{}
	if sandboxTotals {
		coverage.Complete = false
		degraded[UsageSourceSandbox] = struct{}{}
	}
	activeStreams := 0
	for _, key := range streamOrder {
		stream := streamByKey[key]
		observedThrough, target, healthy := evaluateStreamCoverage(stream, monthStart, latestClosed,
			debts.Unfillable(stream.ResourceKind, stream.ServiceID, stream.Kind))
		if !healthy {
			degraded[stream.Source] = struct{}{}
		}
		behind := observedThrough.Before(target)
		if behind || !healthy {
			coverage.Complete = false
		}
		// A stream with an open-ended expectation, or one still catching up, keeps
		// dragging `through` back to what it has actually observed. An ended
		// stream metered to its end does not, degraded or not: its degradation
		// already clears Complete (w4/496).
		if stream.ExpectedThrough == nil || behind {
			activeStreams++
			if observedThrough.Before(coverage.Through) {
				coverage.Through = observedThrough
			}
		}
	}
	if activeStreams == 0 {
		// Every stream ended. If their finite expected ranges are sound, the
		// workspace is a healthy empty current inventory through the last closed
		// hour; otherwise it remains partial but no stale stream drags `through`.
		coverage.Through = latestClosed
	}
	coverage.DegradedSources = slices.Sorted(maps.Keys(degraded))
	if len(coverage.DegradedSources) > maxDegradedSources {
		coverage.DegradedSources = append(coverage.DegradedSources[:maxDegradedSources], "other")
	}
	if coverage.Through.Before(monthStart) {
		coverage.Through = time.Time{}
	}
	return coverage
}

// LatestUsageWindow returns the most recent window_start for one resource and
// meter kind, or zero time if none exist. Tracking each meter independently
// lets a newly-added or temporarily unavailable meter catch up without being
// hidden by a newer row for another meter.
func (s *PGStore) LatestUsageWindow(ctx context.Context, resourceKind, serviceID, kind string) (time.Time, error) {
	var t time.Time
	err := s.Pool.QueryRow(ctx,
		`SELECT COALESCE(MAX(window_start), 'epoch') FROM usage_hourly WHERE resource_kind = $1 AND service_id = $2 AND kind = $3`,
		NormalizeResourceKind(resourceKind), serviceID, kind,
	).Scan(&t)
	if err != nil {
		return time.Time{}, err
	}
	return t, nil
}

// UsageMonthToDate returns month-to-date totals for all services in a
// workspace, grouped by (resource_kind, service_id, kind, tier). now is the
// caller-supplied clock value so tests can drive it without real time. "Month
// to date" is calendar-month-start (UTC) to now.
//
// The query sums usage_hourly and usage_monthly together (w8/m4): a hot month
// has only hourly rows, a compacted month has only its monthly aggregate, and
// a month caught mid-transition (partially compacted at the 48 h clamp) has
// both — the UNION ALL sum is exact in every state, so period queries never
// depend on whether compaction has run yet.
//
// Sandbox CPU and memory recorded before SandboxUsageBilledFrom, and rows the
// meter marked unbilled, come back as rows of their own with Unbilled set.
// usage_monthly holds none of them: CompactUsage drops them instead of folding
// them in. The datastore storage reading that is not the billed one at its
// hour (storageShown) comes back Unbilled too, from usage_hourly and
// usage_monthly alike: compaction keeps both storage readings (w4/m713). An
// egress hour a live attack window covers is left out altogether (w4/m709):
// the read reports the bandwidth that bills, and Render's bill carries no
// attack line either. The object storage egress reading is left out from the
// hour downloads began to bill as egress_bytes (downloadReadingHidden), so a
// download shows as one figure.
func (s *PGStore) UsageMonthToDate(ctx context.Context, workspaceID string, now time.Time) ([]UsageSummaryRow, error) {
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	rows, err := s.Pool.Query(ctx, `
		SELECT service_id, kind, tier, resource_kind, unbilled, SUM(quantity)
		FROM (
			SELECT h.service_id, h.kind, h.tier, h.resource_kind, h.quantity,
			       `+hourlyUsageShown("h", "$4::text[]", "$5::timestamptz", "$6::timestamptz")+` AS unbilled
			FROM usage_hourly h
			WHERE h.workspace_id = $1
			  AND h.window_start >= $2
			  AND h.window_start < $3
			  AND NOT `+egressAttackHour("h")+`
			  AND NOT `+downloadReadingHidden("h.kind", "h.window_start", "hour")+`
			UNION ALL
			SELECT m.service_id, m.kind, m.tier, m.resource_kind, m.quantity,
			       `+monthlyUsageShown("m", "$4::text[]", "$5::timestamptz", "$6::timestamptz")+` AS unbilled
			FROM usage_monthly m
			WHERE m.workspace_id = $1
			  AND m.month = ($2::timestamptz AT TIME ZONE 'UTC')::date
			  AND NOT `+downloadReadingHidden("m.kind", "(m.month::timestamp AT TIME ZONE 'UTC')", "month")+`
		) u
		GROUP BY service_id, kind, tier, resource_kind, unbilled
		HAVING kind IN ('instance_seconds', 'cron_instance_seconds') OR SUM(quantity) <> 0
		ORDER BY service_id, kind, tier, resource_kind, unbilled DESC`,
		workspaceID, monthStart, now, sandboxUsageKinds, s.sandboxUsageBilledFrom(), s.storageCapacityBilledFrom())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []UsageSummaryRow
	for rows.Next() {
		var r UsageSummaryRow
		if err := rows.Scan(&r.ServiceID, &r.Kind, &r.Tier, &r.ResourceKind, &r.Unbilled, &r.Total); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// sandboxUsageKinds are the two meters of Render's sandbox billing model. Their
// rows before SandboxUsageBilledFrom are shown and never billed, like every
// row marked usage_hourly.unbilled.
var sandboxUsageKinds = []string{UsageKindSandboxCPUSeconds, UsageKindSandboxMemoryGBSeconds}

// hourlyNeverBilled is the SQL predicate, over the usage_hourly row aliased
// row, that holds for a row shown and never billed, which compaction drops
// instead of folding in: one the meter marked unbilled, and sandbox CPU and
// memory (kinds, sandboxUsageKinds) from before the switch at from
// (sandboxUsageBilledFrom; NULL when it never happens). CompactUsage drops by
// it, and hourlyUsageShown, which every billed-usage read classifies by,
// starts from it, so no read bills a row compaction would have dropped.
func hourlyNeverBilled(row, kinds, from string) string {
	return fmt.Sprintf(`(%[1]s.unbilled OR (%[1]s.kind = ANY(%[2]s) AND (%[3]s IS NULL OR %[1]s.window_start < %[3]s)))`, row, kinds, from)
}

// hourlyUsageShown is the SQL predicate, over the usage_hourly row aliased
// row, that holds for a row the usage read shows and the bill never charges:
// hourlyNeverBilled, and the datastore storage reading that is not the billed
// one at its hour (storageShown, from storageFrom). UsageMonthToDate marks
// what it holds for Unbilled, and SandboxBilledUsage leaves it out, so a
// sandbox's cost and its usage line can never classify a row apart (w1/m759).
func hourlyUsageShown(row, sandboxKinds, sandboxFrom, storageFrom string) string {
	return `(` + hourlyNeverBilled(row, sandboxKinds, sandboxFrom) + ` OR ` +
		storageShown(row+".kind", row+".window_start", storageFrom) + `)`
}

// monthlyUsageShown is hourlyUsageShown over the usage_monthly row aliased
// row. A compacted month holds no row hourlyNeverBilled held for, so of those
// kinds only a month compacted while no switch was set is shown; the storage
// readings are classified by the month's start, as each of its hours was.
func monthlyUsageShown(row, sandboxKinds, sandboxFrom, storageFrom string) string {
	return fmt.Sprintf(`((%[1]s.kind = ANY(%[2]s) AND %[3]s IS NULL) OR %[4]s)`, row, sandboxKinds, sandboxFrom,
		storageShown(row+".kind", "("+row+".month::timestamp AT TIME ZONE 'UTC')", storageFrom))
}

// sandboxUsageBilledFrom is SandboxUsageBilledFrom as a query argument: NULL
// when the switch never happens.
func (s *PGStore) sandboxUsageBilledFrom() *time.Time {
	if s.SandboxUsageBilledFrom.IsZero() {
		return nil
	}
	at := s.SandboxUsageBilledFrom.UTC()
	return &at
}

// storageShown is the SQL predicate, over a usage row whose kind column is
// kind and whose instant is at, that holds for the datastore storage reading
// shown at $0 rather than billed (w4/m713): the capacity kind before from (or
// always, with from NULL), the used-bytes kind from it on. from is a UTC month
// start (pricing.Sheet.StorageCapacityBilledFrom), so a usage_monthly row's
// month start classifies its whole month the way each of its hours was. Exactly
// one of the two kinds bills any hour, so no hour is billed on both.
func storageShown(kind, at, from string) string {
	return fmt.Sprintf(`((%[1]s = '%[4]s' AND (%[3]s IS NULL OR %[2]s < %[3]s)) OR (%[1]s = '%[5]s' AND %[3]s IS NOT NULL AND %[2]s >= %[3]s))`,
		kind, at, from, UsageKindStorageCapacityGBSeconds, UsageKindStorageGBSeconds)
}

// storageCapacityBilledFrom is StorageCapacityBilledFrom as a query argument:
// NULL when the switch never happens.
func (s *PGStore) storageCapacityBilledFrom() *time.Time {
	if s.StorageCapacityBilledFrom.IsZero() {
		return nil
	}
	at := s.StorageCapacityBilledFrom.UTC()
	return &at
}

// AgentModelEventRetentionMonths is how long agent_model_usage_events outlive
// compaction's boundary: an annual invoice period plus a dispute window
// (ADR091 D6, D10.7). Each event is the evidence behind one charged request.
const AgentModelEventRetentionMonths = 13

// CompactUsage folds every usage_hourly row with window_start < before into
// usage_monthly and purges it (docs/ADR023-usage-metering.md § Retention). It
// also purges agent_model_usage_events older than AgentModelEventRetentionMonths
// (UTC calendar months) before the boundary. A single statement, so purge and
// aggregate are atomic and a re-run is a no-op; the additive ON CONFLICT means
// a straggler row compacted on a later pass adds to its month rather than
// overwriting it. Sandbox CPU and memory recorded before
// SandboxUsageBilledFrom, every row marked unbilled, and every egress hour a
// live attack window covers (w4/m709) were never billed and are purged without
// being folded in. Both datastore storage readings are folded in, the one
// shown at $0 included: UsageMonthToDate classifies a monthly row by its month
// again (storageShown), so a compacted month keeps the used reading beside the
// billed capacity, and its billed total (w4/m713).
func (s *PGStore) CompactUsage(ctx context.Context, before time.Time) (UsageCompaction, error) {
	var res UsageCompaction
	err := s.Pool.QueryRow(ctx, `
		WITH purged_health AS (
			DELETE FROM usage_source_health
			WHERE window_start < $1
		), purged_streams AS (
			DELETE FROM usage_source_streams
			WHERE expected_through IS NOT NULL AND expected_through <= $1
		), purged_model_events AS (
			-- The platform-route request ledger outlives the hourly rows it
			-- fed: per-turn cost and the invoice trace read it (ADR091 D6,
			-- D10.7), so it is kept AgentModelEventRetentionMonths past the
			-- boundary. The month arithmetic runs on UTC wall time, so the
			-- cutoff never depends on the session's TimeZone.
			DELETE FROM agent_model_usage_events
			WHERE window_start < (($1::timestamptz AT TIME ZONE 'UTC') - make_interval(months => $2::int)) AT TIME ZONE 'UTC'
		), purged AS (
			DELETE FROM usage_hourly
			WHERE window_start < $1
			RETURNING workspace_id, service_id, kind, tier, resource_kind, window_start, quantity, unbilled
		), compacted AS (
			INSERT INTO usage_monthly (workspace_id, service_id, kind, tier, resource_kind, month, quantity)
			SELECT workspace_id, service_id, kind, tier, resource_kind,
			       date_trunc('month', window_start AT TIME ZONE 'UTC')::date,
			       SUM(quantity)
			FROM purged p
			WHERE NOT `+hourlyNeverBilled("p", "$3::text[]", "$4::timestamptz")+`
			  AND NOT `+egressAttackHour("p")+`
			GROUP BY workspace_id, service_id, kind, tier, resource_kind,
			         date_trunc('month', window_start AT TIME ZONE 'UTC')
			ON CONFLICT (resource_kind, service_id, kind, tier, month)
			DO UPDATE SET quantity = usage_monthly.quantity + EXCLUDED.quantity
			RETURNING month
		)
		SELECT (SELECT COUNT(*) FROM purged),
		       (SELECT COUNT(DISTINCT month) FROM compacted)`,
		before, AgentModelEventRetentionMonths, sandboxUsageKinds, s.sandboxUsageBilledFrom(),
	).Scan(&res.HourlyRows, &res.Months)
	return res, err
}

// FreeInstanceSecondsByWorkspace is the month-to-date run-seconds every
// workspace's Free services have run since monthStart (w8/m139): the input to
// the 750 Free-instance-hours budget. Only service meter rows of tier free
// count; datastores and paid tiers do not. A free cron job meters into
// cron_instance_seconds from pricing.yaml cronJob.billedFrom (w4/m715), so
// both run-time kinds count, once each — a window writes one or the other,
// never both. Hibernated time is absent because the meter measures running
// pods.
func (s *PGStore) FreeInstanceSecondsByWorkspace(ctx context.Context, monthStart, now time.Time) (map[string]int64, error) {
	rows, err := s.Pool.Query(ctx, freeInstanceSecondsByWorkspaceSQL, monthStart, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var workspaceID string
		var total int64
		if err := rows.Scan(&workspaceID, &total); err != nil {
			return nil, err
		}
		out[workspaceID] = total
	}
	return out, rows.Err()
}

// FreeInstanceSecondsOf is FreeInstanceSecondsByWorkspace for one workspace:
// what a Free web service create or plan change asks before it starts another
// one (w4/m725). Postgres reads it through the workspace's usage index or the
// sweep's month index (0430), whichever costs less.
func (s *PGStore) FreeInstanceSecondsOf(ctx context.Context, workspaceID string, monthStart, now time.Time) (int64, error) {
	var total int64
	err := s.Pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(quantity), 0)::bigint
		FROM (`+freeInstanceUsageRows+`) u
		WHERE workspace_id = $3`, monthStart, now, workspaceID).Scan(&total)
	return total, err
}

// freeInstanceSecondsByWorkspaceSQL sums freeInstanceUsageRows per workspace.
// A workspace whose Free services metered only zeros this month is left out;
// the sweep reads it as spending nothing either way.
const freeInstanceSecondsByWorkspaceSQL = `
		SELECT workspace_id, SUM(quantity)
		FROM (` + freeInstanceUsageRows + `) u
		GROUP BY workspace_id`

// freeInstanceUsageRows is every Free service run-time meter row of the month
// [$1, $2) as (workspace_id, quantity), on the hourly leg and the compacted
// monthly leg: the Free instance-hours budget's input. Only rows with
// quantity > 0 are read, as the partial index the sweep reads the month
// through is filtered (0430, w22/105); a spun-down hour's zero adds nothing.
const freeInstanceUsageRows = `
			SELECT workspace_id, quantity FROM usage_hourly
			WHERE kind IN ('instance_seconds', 'cron_instance_seconds') AND tier = 'free' AND resource_kind = 'service'
			  AND quantity > 0 AND window_start >= $1 AND window_start < $2
			UNION ALL
			SELECT workspace_id, quantity FROM usage_monthly
			WHERE kind IN ('instance_seconds', 'cron_instance_seconds') AND tier = 'free' AND resource_kind = 'service'
			  AND quantity > 0 AND month = ($1::timestamptz AT TIME ZONE 'UTC')::date`

// MonthUsage is one workspace's month-to-date quantity of a metered kind and
// whether it can buy more than its plan includes, by the payment gate's rule
// (PaymentEligibility.AllowsPaidIntent): a bound payment method the customer
// has not removed — neither by a recorded removal nor one Stripe reports
// absent (SetPaymentMethodPresent) — with no removal running, or comped.
// The outbox read withholds a narrower set (only a recorded removal's lock),
// so usage already incurred on an observed-absent card still bills; the
// allowance sweepers and the manual-resume meter read this wider rule, so
// they stop and refuse a workspace the gate refuses.
type MonthUsage struct {
	WorkspaceID string
	Quantity    int64
	CanPay      bool
	// SpendLimitCents is the workspace's monthly pipeline spend limit, which
	// only build minutes heed; nil when it has none (w6/m309).
	SpendLimitCents *int64
}

// BuildSecondsByWorkspace sums each billable workspace's build_seconds in
// [monthStart, now) (w6/m308).
func (s *PGStore) BuildSecondsByWorkspace(ctx context.Context, monthStart, now time.Time) ([]MonthUsage, error) {
	return s.monthUsageByWorkspace(ctx, buildSecondsByWorkspaceSQL, monthStart, now)
}

// EgressBytesByWorkspace sums each billable workspace's egress_bytes in
// [monthStart, now) (w6/m319).
func (s *PGStore) EgressBytesByWorkspace(ctx context.Context, monthStart, now time.Time) ([]MonthUsage, error) {
	return s.monthUsageByWorkspace(ctx, egressBytesByWorkspaceSQL, monthStart, now)
}

// EgressBytesForWorkspace is EgressBytesByWorkspace for one workspace: what
// a manual resume asks before it brings a service back (w5/m929's bandwidth
// twin, #593). The workspace predicate sits inside the aggregation, on the
// same literal kind and quantity > 0 filter the sweep reads through, so
// the partial index still applies and the read scans one workspace's rows
// instead of every billable workspace's month. The zero MonthUsage (no
// row) is a workspace that used none of kind this month, is excluded from
// billing, or is unknown: the sweeper leaves each of them out too.
func (s *PGStore) EgressBytesForWorkspace(ctx context.Context, workspaceID string, monthStart, now time.Time) (MonthUsage, error) {
	rows, err := s.Pool.Query(ctx, egressBytesForWorkspaceSQL, monthStart, now, workspaceID)
	if err != nil {
		return MonthUsage{}, err
	}
	defer rows.Close()
	var u MonthUsage
	if !rows.Next() {
		return MonthUsage{}, rows.Err()
	}
	if err := rows.Scan(&u.WorkspaceID, &u.Quantity, &u.CanPay, &u.SpendLimitCents); err != nil {
		return MonthUsage{}, err
	}
	return u, nil
}

// BuildSecondsForWorkspace is BuildSecondsByWorkspace for one workspace: what
// a create asks when no living sibling carries this month's build-minutes
// stop, so a service born into a stopped month is stamped from birth from
// the meter the sweeper reads, as EgressBytesForWorkspace is for a resume.
// The zero MonthUsage (no row) is a workspace that built none of kind this
// month: the sweeper leaves it out too.
func (s *PGStore) BuildSecondsForWorkspace(ctx context.Context, workspaceID string, monthStart, now time.Time) (MonthUsage, error) {
	rows, err := s.Pool.Query(ctx, buildSecondsForWorkspaceSQL, monthStart, now, workspaceID)
	if err != nil {
		return MonthUsage{}, err
	}
	defer rows.Close()
	var u MonthUsage
	if !rows.Next() {
		return MonthUsage{}, rows.Err()
	}
	if err := rows.Scan(&u.WorkspaceID, &u.Quantity, &u.CanPay, &u.SpendLimitCents); err != nil {
		return MonthUsage{}, err
	}
	return u, nil
}

// monthUsageByWorkspace runs query, one meter's monthUsageByWorkspaceQuery,
// for [monthStart, now).
func (s *PGStore) monthUsageByWorkspace(ctx context.Context, query string, monthStart, now time.Time) ([]MonthUsage, error) {
	rows, err := s.Pool.Query(ctx, query, monthStart, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MonthUsage
	for rows.Next() {
		var u MonthUsage
		if err := rows.Scan(&u.WorkspaceID, &u.Quantity, &u.CanPay, &u.SpendLimitCents); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

var (
	buildSecondsByWorkspaceSQL  = monthUsageByWorkspaceQuery(UsageKindBuildSeconds)
	buildSecondsForWorkspaceSQL = monthUsageForWorkspaceQuery(UsageKindBuildSeconds)
	egressBytesByWorkspaceSQL   = monthUsageByWorkspaceQuery(UsageKindEgressBytes)
	egressBytesForWorkspaceSQL  = monthUsageForWorkspaceQuery(UsageKindEgressBytes)
)

// monthUsageByWorkspaceQuery sums each billable workspace's kind in
// [$1, $2), with whether it can pay for more. A workspace excluded from
// billing is never stopped and is left out, and so is one that used none of
// kind: the meters write an hour's zero row too. An egress hour a live attack
// window covers is not counted (w4/m709), so those bytes spin nothing down and
// a workspace spun down by them alone resumes on the next sweep.
//
// The kind is a literal and only rows with quantity > 0 are read, as the
// partial index each sweep reads the month through is filtered (0429,
// w22/104): a generic prepared plan cannot match a parameter to it. The sum
// per workspace comes before the joins, so they meet one row per workspace
// instead of one per hour.
func monthUsageByWorkspaceQuery(kind string) string {
	return monthUsageQuery(kind, "")
}

// monthUsageForWorkspaceQuery is monthUsageByWorkspaceQuery for one
// workspace ($3), the predicate inside the aggregation on both legs.
func monthUsageForWorkspaceQuery(kind string) string {
	return monthUsageQuery(kind, " AND h.workspace_id = $3")
}

func monthUsageQuery(kind, workspaceHourly string) string {
	attack := ""
	if kind == UsageKindEgressBytes {
		attack = ` AND NOT ` + egressAttackWindowOver("h")
	}
	workspaceMonthly := ""
	if workspaceHourly != "" {
		workspaceMonthly = `
				  AND workspace_id = $3`
	}
	return `
		SELECT u.workspace_id, u.quantity,
		       (t.billing_comped OR (m.payment_method_bound_at IS NOT NULL AND m.payment_method_removed_at IS NULL AND (m.payment_method_removing_until IS NULL OR m.payment_method_removing_until <= now()))), t.pipeline_spend_limit_cents
		FROM (
			SELECT workspace_id, SUM(quantity)::bigint AS quantity
			FROM (
				SELECT h.workspace_id, h.quantity FROM usage_hourly h
				WHERE h.kind = '` + kind + `' AND h.quantity > 0
				  AND h.window_start >= $1 AND h.window_start < $2` + attack + workspaceHourly + `
				UNION ALL
				SELECT workspace_id, quantity FROM usage_monthly
				WHERE kind = '` + kind + `' AND quantity > 0
				  AND month = ($1::timestamptz AT TIME ZONE 'UTC')::date` + workspaceMonthly + `
			) r
			GROUP BY workspace_id
		) u
		JOIN tenants t ON t.id = u.workspace_id
		LEFT JOIN billing_provider_mappings m ON m.workspace_id = u.workspace_id
		WHERE NOT t.billing_excluded`
}

// PipelineSpendLimit is workspaceID's monthly pipeline spend limit in cents;
// nil when it has none (w6/m309).
func (s *PGStore) PipelineSpendLimit(ctx context.Context, workspaceID string) (*int64, error) {
	var cents *int64
	err := s.Pool.QueryRow(ctx, `SELECT pipeline_spend_limit_cents FROM tenants WHERE id = $1`, workspaceID).Scan(&cents)
	if err != nil {
		return nil, classify("pipeline spend limit", err)
	}
	return cents, nil
}

// SetPipelineSpendLimit sets workspaceID's monthly pipeline spend limit in
// cents; nil removes it.
func (s *PGStore) SetPipelineSpendLimit(ctx context.Context, workspaceID string, cents *int64) error {
	tag, err := s.Pool.Exec(ctx, `UPDATE tenants SET pipeline_spend_limit_cents = $2 WHERE id = $1`, workspaceID, cents)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ClaimFreeHoursNotice records that stage ('warned' or 'exhausted') has been
// claimed for workspaceID's month and reports whether this caller won the
// claim; exactly one replica sends each email each month.
func (s *PGStore) ClaimFreeHoursNotice(ctx context.Context, workspaceID string, month time.Time, stage string) (bool, error) {
	return s.claimMonthlyNotice(ctx, "free_hours_notices", workspaceID, month, stage)
}

// ClaimBuildMinutesNotice is ClaimFreeHoursNotice for build-minutes emails.
func (s *PGStore) ClaimBuildMinutesNotice(ctx context.Context, workspaceID string, month time.Time, stage string) (bool, error) {
	return s.claimMonthlyNotice(ctx, "build_minutes_notices", workspaceID, month, stage)
}

// ClaimBandwidthNotice is ClaimFreeHoursNotice for included-bandwidth emails.
func (s *PGStore) ClaimBandwidthNotice(ctx context.Context, workspaceID string, month time.Time, stage string) (bool, error) {
	return s.claimMonthlyNotice(ctx, "bandwidth_notices", workspaceID, month, stage)
}

// claimMonthlyNotice inserts (workspace, month, stage) into table, one of the
// constant notice tables above, and reports whether this caller inserted it.
func (s *PGStore) claimMonthlyNotice(ctx context.Context, table, workspaceID string, month time.Time, stage string) (bool, error) {
	tag, err := s.Pool.Exec(ctx, `
		INSERT INTO `+table+` (workspace_id, month, stage)
		VALUES ($1, $2::date, $3)
		ON CONFLICT DO NOTHING`, workspaceID, month.UTC().Format("2006-01-02"), stage)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}
