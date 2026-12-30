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
	"time"

	"github.com/jackc/pgx/v5"
)

// SandboxTenantKey is one workspace's OpenSandbox tenant credential. It is
// used only by the internal metering poller and must never be logged.
type SandboxTenantKey struct {
	WorkspaceID string
	APIKey      string
}

// SandboxMeterObservation is one authoritative OpenSandbox phase sample.
// WeightMilli is the sandbox shape expressed as milli-vCPU equivalents, with
// memory folded in at the documented AgentCore CPU:memory price ratio.
type SandboxMeterObservation struct {
	WorkspaceID string
	SandboxID   string
	Phase       string
	Tier        string
	WeightMilli int64
	// MemoryMiB is the sandbox's allocated memory, for the memory meter
	// (UsageKindSandboxMemoryGBSeconds). 0 means unknown: a sandbox created
	// before the shape was stamped is not memory-metered rather than guessed.
	MemoryMiB int64
	// StorageRef is where the registry holds this sandbox's suspend image: the
	// substrate sandbox id, which differs from SandboxID (the tenant-facing one).
	// Empty opts the sandbox out of the storage meter (agent-session sandboxes,
	// whose cost is the session's, ADR047 D6).
	StorageRef string
	// Read marks a phase OpenSandbox answered, to a poll's list or to a by-id
	// lookup. Only a `suspended` it answered opens the sandbox's storage object:
	// a suspend's own `suspended` is recorded when the pause is accepted, before
	// its image commit has succeeded and while the registry holds no image to
	// size.
	Read bool
	// Start marks the sample of a create that settles. The row it is made from
	// can be older than what the sandbox did since, so it counts only while the
	// sandbox was last sampled as created, or never.
	Start bool
	// PodName is the pod running the sandbox, in the workspace's sandbox
	// namespace. A running sample with a pod name opens (or continues) the
	// sandbox's running interval, which the used-CPU meter reads by pod name
	// (w22/m314); empty records no interval.
	PodName string
	// UsageBilled marks a sandbox billed as Render bills one from
	// PGStore.SandboxUsageBilledFrom: used CPU plus allocated memory. False is
	// an agent session's sandbox, whose cost is its session's (ADR047 D6): it
	// keeps the weighted allocated-shape meter until
	// PGStore.AgentSandboxUsageBilledFrom, its used CPU and allocated memory
	// recorded beside it as unbilled rows, and from then on is billed on use
	// too (w6/m566).
	UsageBilled bool
	// ObservedAt is when the sandbox was in Phase. A phase OpenSandbox answered
	// is dated as early as the answer can be from (sandbox.Meter.ObserveRead),
	// so the sample of a verb that finished meanwhile is the newer one.
	ObservedAt time.Time
	// ReachedAt is when OpenSandbox says the sandbox reached Phase, in whole
	// seconds, in a phase it answered; zero when it does not say.
	ReachedAt time.Time
}

// retainsImage reports whether a phase holds a suspend image the storage meter
// charges for. `suspending` is neutral: the image is not committed yet (or, on
// the way back, the sandbox has not resumed).
func retainsImage(phase string) bool { return phase == "suspended" || phase == "suspending" }

// suspendBeginLimit is how long an accepted suspend may take to begin. After it
// the suspend has failed, and a sandbox that still runs is metered again.
const suspendBeginLimit = 5 * time.Minute

// suspendNotBegun reports whether OpenSandbox answered `running` for a sandbox
// whose meter a suspend has closed only because its controller has not acted on
// the suspend yet: it says the sandbox has been running since before then. That
// is under 0.1 s, or as long as no controller runs (w6/537). A sandbox that a
// failed suspend or a resume brought back has been running since after.
func suspendNotBegun(prior sandboxMeterState, obs SandboxMeterObservation) bool {
	return obs.Read && obs.Phase == "running" && retainsImage(prior.phase) &&
		!obs.ReachedAt.IsZero() && !obs.ReachedAt.After(prior.observedAt) &&
		obs.ObservedAt.Before(prior.observedAt.Add(suspendBeginLimit))
}

// syncSandboxStorage drives the storage object from a phase transition, inside
// the cursor's transaction: a `suspended` OpenSandbox answered opens it
// (idempotently), and leaving suspended/suspending for anything else closes it.
// Any other suspending or suspended sample (a suspend's own, a read still in
// Pausing) records the image's ref without opening anything, so a sandbox
// resumed or ended before a read saw it suspended still has its image reaped
// (w9/m1170).
func syncSandboxStorage(ctx context.Context, tx pgx.Tx, obs SandboxMeterObservation, priorPhase string) error {
	if obs.Read && obs.Phase == "suspended" && obs.StorageRef != "" {
		return startSandboxStorageTx(ctx, tx, obs.WorkspaceID, obs.SandboxID, StorageKindRootfs, obs.StorageRef, obs.ObservedAt)
	}
	if retainsImage(obs.Phase) && obs.StorageRef != "" {
		if err := noteSandboxImageTx(ctx, tx, obs.WorkspaceID, obs.SandboxID, obs.StorageRef, obs.ObservedAt); err != nil {
			return err
		}
	}
	if retainsImage(priorPhase) && !retainsImage(obs.Phase) {
		if err := endSandboxStorageTx(ctx, tx, obs.WorkspaceID, obs.SandboxID, obs.ObservedAt); err != nil {
			return err
		}
	}
	if obs.Phase == "terminated" {
		return queueSandboxImageReapTx(ctx, tx, obs.WorkspaceID, obs.SandboxID)
	}
	return nil
}

// ListSandboxTenantKeys lets the internal poller enumerate tenant-scoped
// OpenSandbox views without weakening the public workspace isolation seam.
func (s *PGStore) ListSandboxTenantKeys(ctx context.Context) ([]SandboxTenantKey, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT workspace_id, api_key
		FROM sandbox_tenant_keys
		ORDER BY workspace_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SandboxTenantKey
	for rows.Next() {
		var key SandboxTenantKey
		if err := rows.Scan(&key.WorkspaceID, &key.APIKey); err != nil {
			return nil, err
		}
		out = append(out, key)
	}
	return out, rows.Err()
}

type sandboxMeterState struct {
	phase, tier     string
	weight          int64
	memoryMiB       int64
	usageBilled     bool
	observedAt      time.Time
	remainder       int64
	memoryRemainder int64
}

// loadSandboxMeterState reads and row-locks one sandbox's cursor; found is
// false for a sandbox the meter has not seen.
func loadSandboxMeterState(ctx context.Context, tx pgx.Tx, workspaceID, sandboxID string) (st sandboxMeterState, found bool, err error) {
	err = tx.QueryRow(ctx, `
		SELECT phase, tier, weight_milli, memory_mib, usage_billed, observed_at, remainder_nanos, memory_remainder
		FROM sandbox_meter_states
		WHERE workspace_id = $1 AND sandbox_id = $2
		FOR UPDATE`, workspaceID, sandboxID,
	).Scan(&st.phase, &st.tier, &st.weight, &st.memoryMiB, &st.usageBilled, &st.observedAt, &st.remainder, &st.memoryRemainder)
	if err == pgx.ErrNoRows {
		return st, false, nil
	}
	return st, err == nil, err
}

// ErrSandboxCreateEnded is ObserveSandboxMeter's answer to a sample of what the
// create of a sandbox went on to make after a terminate ended it
// (EndSandboxCreate) and that is still to be removed. The sample is recorded as
// terminated, whatever phase it saw, so the sandbox is charged for nothing.
var ErrSandboxCreateEnded = errors.New("the sandbox was terminated during its create")

// SandboxHasRun reports whether phase is one that only a sandbox that has run
// reaches.
func SandboxHasRun(phase string) bool {
	return phase == "running" || phase == "resuming" || retainsImage(phase)
}

// sandboxCreateEnded reports whether a terminate ended the sandbox during its
// create and what that create makes is still to be removed.
func sandboxCreateEnded(ctx context.Context, tx pgx.Tx, workspaceID, sandboxID string) (bool, error) {
	var ended bool
	err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM sandbox_records
		WHERE workspace_id = $1 AND sandbox_id = $2 AND creating_until IS NOT NULL AND terminated_at IS NOT NULL)`,
		workspaceID, sandboxID).Scan(&ended)
	return ended, err
}

// ObserveSandboxMeter atomically advances one sandbox cursor and accrues the
// non-overlapping interval since its previous observation. Only an interval
// whose previous phase was running is charged; creating/resuming/suspended/
// errored/terminated intervals are zero. Replaying or racing an older sample is
// a no-op, which is the restart/retry no-double-count guarantee, and so is the
// Start of a sandbox sampled since it started, or a `running` read of one whose
// suspend has not begun. A sample of a sandbox a terminate ended during its
// create answers ErrSandboxCreateEnded; the record that says so is read only
// until the sandbox has been seen running.
func (s *PGStore) ObserveSandboxMeter(ctx context.Context, obs SandboxMeterObservation) error {
	if obs.WorkspaceID == "" || obs.SandboxID == "" || obs.Phase == "" || obs.WeightMilli <= 0 || obs.WeightMilli > 1_000_000 ||
		obs.MemoryMiB < 0 || obs.MemoryMiB > 1_000_000 || obs.ObservedAt.IsZero() {
		return fmt.Errorf("invalid sandbox meter observation")
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// A row lock cannot serialize two concurrent first observations because the
	// row does not exist yet. This transaction-scoped advisory lock closes that
	// one gap without introducing a global meter lock.
	if err := lockSandboxMeter(ctx, tx, obs.WorkspaceID, obs.SandboxID); err != nil {
		return err
	}

	prior, found, err := loadSandboxMeterState(ctx, tx, obs.WorkspaceID, obs.SandboxID)
	if err != nil {
		return err
	}
	if found && (obs.Start && prior.phase != "creating" || suspendNotBegun(prior, obs)) {
		return nil
	}
	ended := false
	if obs.Phase != "terminated" && !SandboxHasRun(prior.phase) {
		if ended, err = sandboxCreateEnded(ctx, tx, obs.WorkspaceID, obs.SandboxID); err != nil {
			return err
		}
	}
	if ended {
		obs.Phase = "terminated"
	}
	if err := s.advanceSandboxMeterTx(ctx, tx, obs, prior, found); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	if ended {
		return ErrSandboxCreateEnded
	}
	return nil
}

// advanceSandboxMeterTx moves the cursor prior (none when found is false) to
// obs in the caller's transaction, which holds the sandbox's advisory lock.
func (s *PGStore) advanceSandboxMeterTx(ctx context.Context, tx pgx.Tx, obs SandboxMeterObservation, prior sandboxMeterState, found bool) error {
	if !found {
		_, err := tx.Exec(ctx, `
			INSERT INTO sandbox_meter_states
			    (workspace_id, sandbox_id, phase, tier, weight_milli, memory_mib, usage_billed, observed_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
			obs.WorkspaceID, obs.SandboxID, obs.Phase, obs.Tier, obs.WeightMilli, obs.MemoryMiB, obs.UsageBilled, obs.ObservedAt.UTC())
		if err != nil {
			return err
		}
		if err := syncSandboxInterval(ctx, tx, obs); err != nil {
			return err
		}
		return syncSandboxStorage(ctx, tx, obs, "")
	}
	if !obs.ObservedAt.After(prior.observedAt) {
		return nil
	}

	if prior.phase == "running" {
		if err := s.accrueSandboxInterval(ctx, tx, obs.WorkspaceID, obs.SandboxID, &prior, obs.ObservedAt.UTC()); err != nil {
			return err
		}
	}
	_, err := tx.Exec(ctx, `
		UPDATE sandbox_meter_states
		SET phase = $3, tier = $4, weight_milli = $5, memory_mib = $6, observed_at = $7,
		    remainder_nanos = $8, memory_remainder = $9, usage_billed = $10
		WHERE workspace_id = $1 AND sandbox_id = $2`,
		obs.WorkspaceID, obs.SandboxID, obs.Phase, obs.Tier, obs.WeightMilli, obs.MemoryMiB, obs.ObservedAt.UTC(),
		prior.remainder, prior.memoryRemainder, obs.UsageBilled)
	if err != nil {
		return err
	}
	if err := syncSandboxInterval(ctx, tx, obs); err != nil {
		return err
	}
	return syncSandboxStorage(ctx, tx, obs, prior.phase)
}

// TerminateMissingSandboxMeters closes active cursors absent from one complete
// tenant-scoped OpenSandbox list. The caller invokes it only after a successful
// list, so an upstream outage never turns running sandboxes into terminated
// ones. The last known running interval accrues through observedAt.
func (s *PGStore) TerminateMissingSandboxMeters(ctx context.Context, workspaceID string, seen []string, observedAt time.Time) error {
	rows, err := s.Pool.Query(ctx, `
		SELECT sandbox_id
		FROM sandbox_meter_states
		WHERE workspace_id = $1 AND phase <> 'terminated'
		  AND NOT (sandbox_id = ANY($2::text[]))`, workspaceID, seen)
	if err != nil {
		return err
	}
	var missing []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		missing = append(missing, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range missing {
		if err := s.terminateSandboxMeter(ctx, workspaceID, id, observedAt); err != nil {
			return err
		}
	}
	return nil
}

func (s *PGStore) terminateSandboxMeter(ctx context.Context, workspaceID, sandboxID string, observedAt time.Time) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockSandboxMeter(ctx, tx, workspaceID, sandboxID); err != nil {
		return err
	}
	prior, found, err := loadSandboxMeterState(ctx, tx, workspaceID, sandboxID)
	if err != nil {
		return err
	}
	if !found || !observedAt.After(prior.observedAt) || prior.phase == "terminated" {
		return tx.Commit(ctx)
	}
	if err := s.closeSandboxMeterTx(ctx, tx, workspaceID, sandboxID, &prior, observedAt.UTC()); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// closeSandboxMeterTx ends a live cursor at at, never before its last sample,
// in the caller's transaction, which holds the sandbox's advisory lock.
func (s *PGStore) closeSandboxMeterTx(ctx context.Context, tx pgx.Tx, workspaceID, sandboxID string, prior *sandboxMeterState, at time.Time) error {
	if prior.phase == "running" {
		if err := s.accrueSandboxInterval(ctx, tx, workspaceID, sandboxID, prior, at); err != nil {
			return err
		}
	}
	_, err := tx.Exec(ctx, `
		UPDATE sandbox_meter_states
		SET phase = 'terminated', observed_at = $3, remainder_nanos = $4, memory_remainder = $5
		WHERE workspace_id = $1 AND sandbox_id = $2`,
		workspaceID, sandboxID, at, prior.remainder, prior.memoryRemainder)
	if err != nil {
		return err
	}
	if err := endSandboxIntervalTx(ctx, tx, workspaceID, sandboxID, at); err != nil {
		return err
	}
	// A sandbox that vanished (terminated, or expired at pause + 30 days) no
	// longer retains its image, and what the registry still holds is queued for
	// deletion.
	if retainsImage(prior.phase) {
		if err := endSandboxStorageTx(ctx, tx, workspaceID, sandboxID, at); err != nil {
			return err
		}
	}
	return queueSandboxImageReapTx(ctx, tx, workspaceID, sandboxID)
}

// keylessPastDeadline is the SQL condition, on sandbox_records r with now as
// parameter $n, for a live record past its lifetime deadline (pastDeadline)
// whose workspace has no tenant key.
func keylessPastDeadline(n int) string {
	return pastDeadline(n) + ` AND NOT EXISTS (SELECT 1 FROM sandbox_tenant_keys k WHERE k.workspace_id = r.workspace_id)`
}

// EndKeylessSandboxes ends the sandboxes past their lifetime deadline in
// workspaces without an OpenSandbox tenant key, and reports how many (w6/493).
// Every sweep lists a workspace's sandboxes through its key, so without one
// neither TerminateMissingSandboxMeters nor EndAbsentSandboxes runs for it, and
// a suspended sandbox's storage accrued with no end. The deadline needs no
// list: only a call made with a key moves it. Each sandbox ends at its deadline,
// not at now: its record, its meter and its retained image, which is queued
// for the reaper as any ended sandbox's is. One before its deadline, or without
// one, waits for the workspace's next sandbox call, which mints a key again
// (SandboxKeyForWorkspace).
func (s *PGStore) EndKeylessSandboxes(ctx context.Context, now time.Time) (int, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT workspace_id, sandbox_id FROM sandbox_records r
		WHERE `+keylessPastDeadline(1)+`
		ORDER BY expires_at`, now)
	if err != nil {
		return 0, err
	}
	type key struct{ WorkspaceID, SandboxID string }
	due, err := pgx.CollectRows(rows, pgx.RowToStructByPos[key])
	if err != nil {
		return 0, err
	}
	ended := 0
	var errs []error
	for _, k := range due {
		ok, err := s.endKeylessSandbox(ctx, k.WorkspaceID, k.SandboxID, now)
		if err != nil {
			errs = append(errs, fmt.Errorf("end sandbox %s: %w", k.SandboxID, err))
		} else if ok {
			ended++
		}
	}
	return ended, errors.Join(errs...)
}

// endKeylessSandbox ends one sandbox EndKeylessSandboxes found. It is false
// when the record is no longer due: another replica ended it, or its workspace
// has a key again, and so its sweeps.
func (s *PGStore) endKeylessSandbox(ctx context.Context, workspaceID, sandboxID string, now time.Time) (bool, error) {
	ended := false
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if err := lockSandboxMeter(ctx, tx, workspaceID, sandboxID); err != nil {
			return err
		}
		var deadline time.Time
		err := tx.QueryRow(ctx, `
			UPDATE sandbox_records r SET terminated_at = expires_at
			WHERE workspace_id = $1 AND sandbox_id = $2 AND `+keylessPastDeadline(3)+`
			RETURNING expires_at`, workspaceID, sandboxID, now).Scan(&deadline)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		ended = true
		// First, so that a sample taken after the deadline does not extend it.
		if err := endSandboxStorageTx(ctx, tx, workspaceID, sandboxID, deadline); err != nil {
			return err
		}
		prior, found, err := loadSandboxMeterState(ctx, tx, workspaceID, sandboxID)
		if err != nil || !found || prior.phase == "terminated" {
			return err
		}
		return s.closeSandboxMeterTx(ctx, tx, workspaceID, sandboxID, &prior, laterOf(deadline, prior.observedAt).UTC())
	})
	return ended && err == nil, err
}

// The two running meters divide nanoseconds x per-second amount by these:
// weighted milli-vCPU units are per second, memory is MiB per GiB-second.
const (
	sandboxWeightDivisor = int64(time.Second)
	sandboxMemoryDivisor = 1024 * int64(time.Second)
)

// sandboxUsageChunk is one UTC hour's share of an interval. unbilled marks it
// shown and never charged (usage_hourly.unbilled).
type sandboxUsageChunk struct {
	window   time.Time
	quantity int64
	unbilled bool
}

// sandboxIntervalChunks splits an interval at UTC hour boundaries into whole
// units of (nanoseconds x perSecond) / divisor. The remainder carries the
// sub-unit part across samples so a fast poll cadence cannot systematically
// round usage down.
func sandboxIntervalChunks(perSecond, divisor int64, start, end time.Time, remainder int64) ([]sandboxUsageChunk, int64) {
	var chunks []sandboxUsageChunk
	for cursor := start.UTC(); cursor.Before(end); {
		window := cursor.Truncate(time.Hour)
		segmentEnd := window.Add(time.Hour)
		if end.Before(segmentEnd) {
			segmentEnd = end
		}
		numerator := segmentEnd.Sub(cursor).Nanoseconds()*perSecond + remainder
		quantity := numerator / divisor
		remainder = numerator % divisor
		if quantity > 0 {
			chunks = append(chunks, sandboxUsageChunk{window: window, quantity: quantity})
		}
		cursor = segmentEnd
	}
	return chunks, remainder
}

// addSandboxUsage adds each chunk to the sandbox's usage_hourly row of one kind
// and returns the total added to rows that are billed (not marked unbilled). A
// sandbox is billed one way in a given hour, so a row keeps the mark it was
// created with, and the total follows the row's mark, not the chunk's: an hour
// a binary from before a switch began stays as it marked it.
func addSandboxUsage(ctx context.Context, tx pgx.Tx, workspaceID, sandboxID, kind, tier string, chunks []sandboxUsageChunk) (int64, error) {
	var total int64
	for _, chunk := range chunks {
		var unbilled bool
		err := addToOpenUsageHour(kind, ResourceKindSandbox, chunk.window, func(window time.Time) (bool, error) {
			err := tx.QueryRow(ctx, `
				INSERT INTO usage_hourly
				    (workspace_id, service_id, kind, tier, resource_kind, window_start, quantity, unbilled)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
				ON CONFLICT (resource_kind, service_id, kind, tier, window_start)
				DO UPDATE SET quantity = usage_hourly.quantity + EXCLUDED.quantity
				WHERE `+usageRowOpenSQL+`
				RETURNING unbilled`,
				workspaceID, sandboxID, kind, tier, ResourceKindSandbox, window, chunk.quantity, chunk.unbilled).Scan(&unbilled)
			return !rowMissing(err), ignoreRowMissing(err)
		})
		if err != nil {
			return total, err
		}
		if !unbilled {
			total += chunk.quantity
		}
	}
	return total, nil
}

// sandboxUsageSwitch is when billing switches to used CPU plus allocated
// memory for a sandbox: SandboxUsageBilledFrom for one billed as Render bills
// one, AgentSandboxUsageBilledFrom for an agent session's (w6/m566). Zero is
// never.
func (s *PGStore) sandboxUsageSwitch(usageBilled bool) time.Time {
	if usageBilled {
		return s.SandboxUsageBilledFrom
	}
	return s.AgentSandboxUsageBilledFrom
}

// sandboxUsageUnbilled reports whether a sandbox's CPU or memory row of the
// hour starting at window is marked unbilled: an agent session's sandbox's
// before its switch, which its weighted charge pays for (w6/m566). A sandbox
// billed as Render bills one never marks a row; the reads leave its rows
// before SandboxUsageBilledFrom out of the bill by their hour.
func (s *PGStore) sandboxUsageUnbilled(usageBilled bool, window time.Time) bool {
	if usageBilled {
		return false
	}
	at := s.AgentSandboxUsageBilledFrom
	return at.IsZero() || window.Before(at)
}

// accrueSandboxInterval adds the running interval prior.observedAt..end to the
// sandbox's meters and advances prior's remainders. Both land in the caller's
// transaction with the cursor update.
//
// Before the sandbox's switch (sandboxUsageSwitch) it writes the weighted
// compute meter, which is billed, and its allocated memory, which is shown:
// unbilled by its hour for a sandbox billed as Render bills one, marked
// unbilled for an agent session's. From the switch on it writes memory only,
// billed; the CPU comes from the used-CPU meter (AccrueSandboxCPUWindow). No
// second is billed on two meters, and the switch is an hour boundary, so no
// hour's row is either.
func (s *PGStore) accrueSandboxInterval(ctx context.Context, tx pgx.Tx, workspaceID, sandboxID string, prior *sandboxMeterState, end time.Time) error {
	weightedEnd := end
	if switchAt := s.sandboxUsageSwitch(prior.usageBilled); !switchAt.IsZero() && switchAt.Before(end) {
		weightedEnd = switchAt
	}
	var compute, memory int64
	if prior.observedAt.Before(weightedEnd) {
		chunks, remainder := sandboxIntervalChunks(prior.weight, sandboxWeightDivisor, prior.observedAt, weightedEnd, prior.remainder)
		var err error
		if compute, err = addSandboxUsage(ctx, tx, workspaceID, sandboxID, UsageKindSandboxComputeSeconds, prior.tier, chunks); err != nil {
			return err
		}
		prior.remainder = remainder
	}
	if prior.memoryMiB > 0 {
		memChunks, memRemainder := sandboxIntervalChunks(prior.memoryMiB, sandboxMemoryDivisor, prior.observedAt, end, prior.memoryRemainder)
		for i := range memChunks {
			memChunks[i].unbilled = s.sandboxUsageUnbilled(prior.usageBilled, memChunks[i].window)
		}
		var err error
		if memory, err = addSandboxUsage(ctx, tx, workspaceID, sandboxID, UsageKindSandboxMemoryGBSeconds, prior.tier, memChunks); err != nil {
			return err
		}
		prior.memoryRemainder = memRemainder
	}
	// The session that owns this sandbox, if any, carries running totals for
	// its outcome.cost (w9/m178): the weighted compute billed before the
	// switch and the memory billed from it (w6/m566). A sandbox billed as
	// Render bills one is never a session's, and a sandbox no session adopted
	// updates nothing.
	if prior.usageBilled {
		return nil
	}
	return addAgentSessionSandboxUsage(ctx, tx, workspaceID, sandboxID, SandboxUsage{ComputeMilliSeconds: compute, MemoryGBSeconds: memory})
}

// addAgentSessionSandboxUsage adds what a sandbox's meters just billed to the
// totals of the agent session that adopted it, in the meter's transaction; a
// sandbox no session adopted updates nothing, and nothing billed writes
// nothing.
func addAgentSessionSandboxUsage(ctx context.Context, tx pgx.Tx, workspaceID, sandboxID string, u SandboxUsage) error {
	if u == (SandboxUsage{}) {
		return nil
	}
	_, err := tx.Exec(ctx, `
		UPDATE agent_session_sandboxes
		SET compute_milli_seconds = compute_milli_seconds + $3, cpu_seconds = cpu_seconds + $4,
		    memory_gb_seconds = memory_gb_seconds + $5
		WHERE workspace_id = $1 AND sandbox_id = $2`,
		workspaceID, sandboxID, u.ComputeMilliSeconds, u.CPUSeconds, u.MemoryGBSeconds)
	return err
}

// lockSandboxMeter serializes one sandbox's accruals, the cursor's and the CPU
// meter's, with each other and with the agent_session_bind_sandbox trigger
// (migrations 0206, 0345), which seeds a newly adopted sandbox's session totals
// from usage_hourly under the same key.
func lockSandboxMeter(ctx context.Context, tx pgx.Tx, workspaceID, sandboxID string) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, workspaceID+"|"+sandboxID)
	return err
}

// SandboxUsage is what the sandbox meters billed, kind by kind: the weighted
// milli-vCPU seconds (sandbox_compute_seconds), used CPU-seconds, allocated
// GiB-seconds and the retained image's GB-seconds while suspended
// (sandbox_snapshot_gb_seconds). For one agent session's sandboxes across its
// turns (AgentSessionSandboxUsage) it is the weighted compute of the hours
// before AgentSandboxUsageBilledFrom (w9/m178) and the CPU and memory of the
// hours from it (w6/m566), with no retained image; a session whose sandboxes
// predate attribution reads zero. For one sandbox's own cost
// (SandboxBilledUsage, w1/m759) it is every billed row keyed to it.
type SandboxUsage struct {
	ComputeMilliSeconds int64
	CPUSeconds          int64
	MemoryGBSeconds     int64
	SnapshotGBSeconds   int64
}

// AgentSessionSandboxUsage reads the totals the meters attributed to one agent
// session (agent_session_sandboxes, migrations 0206 and 0345).
func (s *PGStore) AgentSessionSandboxUsage(ctx context.Context, sessionID string) (SandboxUsage, error) {
	var u SandboxUsage
	err := s.Pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(compute_milli_seconds), 0)::bigint, COALESCE(SUM(cpu_seconds), 0)::bigint,
		       COALESCE(SUM(memory_gb_seconds), 0)::bigint
		FROM agent_session_sandboxes WHERE session_id = $1`, sessionID).Scan(&u.ComputeMilliSeconds, &u.CPUSeconds, &u.MemoryGBSeconds)
	return u, err
}
