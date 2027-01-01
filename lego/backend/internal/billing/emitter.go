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

package billing

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/pricing"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

const (
	// DefaultSealHours is the export ceiling (ADR040 §3): a usage_hourly row
	// not settled earlier is exported once it is this old, which is when no
	// meter's catch-up can still write it. Settled export (w2/m1204) sends most
	// rows minutes after their hour; the ceiling bounds an outage. Overridable
	// via BEX_STRIPE_SEAL_HOURS, but never below the usage rollup's catch-up
	// window (ClampSealHours) — see that function for the integrity invariant.
	DefaultSealHours = 48 * time.Hour

	// BackfillHorizon bounds how far back the emitter ever ships when
	// BEX_STRIPE_EPOCH is unset (§7): the effective floor is
	// max(epoch, now−BackfillHorizon). Stripe rejects meter-event timestamps
	// older than 35 calendar days; 34 days leaves a timezone/API-latency margin
	// and prevents a first enable from billing unbounded history.
	BackfillHorizon = 34 * 24 * time.Hour

	// DefaultInterval is how often the emitter runs its full pass: the rows
	// the ceiling reaches, the quarantine and the outbox metrics. Rows that
	// ship sooner ride the FastInterval pass.
	DefaultInterval = time.Hour

	// DefaultBatchLimit caps rows fetched per outbox pass; emitOnce loops until
	// the backlog drains, so this only bounds memory + one ingest fan-out.
	DefaultBatchLimit = 1000

	// DefaultFastSeal is how long after its window starts a fast-kind row is
	// sealed: the hour itself plus five minutes for an in-flight record
	// transaction to commit. A fast kind is written only while its hour is
	// open and never rewritten (ADR091 D3), so it is final once the hour ends.
	DefaultFastSeal = time.Hour + 5*time.Minute

	// DefaultFastInterval is how often the emitter exports fast-kind rows, so
	// the agent model cost meter reaches Stripe about five minutes after its
	// hour closes (ADR091 D3/D10.2) rather than after the 48h seal, and with
	// settled export on, every settled row (w2/m1204).
	DefaultFastInterval = 5 * time.Minute

	// DefaultSettledAfter is how long after its window starts a row may be
	// exported as settled: the hour itself plus five minutes, for an in-flight
	// write to commit and for the sandbox meters' polls to land (w2/m1204).
	DefaultSettledAfter = time.Hour + 5*time.Minute

	// ProviderDedupWindow is Stripe v1 meter events' documented rolling
	// identifier uniqueness window. Attempts older than this are quarantined for
	// reconciliation rather than replayed.
	ProviderDedupWindow = 24 * time.Hour
)

// ClampSealHours raises a configured export ceiling to at least catchupWindow —
// the window during which the usage rollup may still write a usage_hourly row
// (usage.CatchupWindow). The emitter exports every row, settled or not, once it
// is older than SealHours; if that were shorter than catchupWindow, a row no
// meter had finished with could ship and then meet a later catch-up write
// (w7/m57). Since w2/m1203 such a write is refused or moved to the open hour,
// so the row would stay as shipped but short; the clamp keeps the ceiling clear
// of the catch-up, so only a settled row ships early (w2/m1204). The
// composition root (cmd/api) passes usage.CatchupWindow so the two packages'
// constants are coupled by code, not by a 48h==48h coincidence.
func ClampSealHours(configured, catchupWindow time.Duration) time.Duration {
	if configured < catchupWindow {
		return catchupWindow
	}
	return configured
}

// SettledMode is BEX_STRIPE_EXPORT_SETTLED (w2/m1204, ADR040 §3): whether a
// row is exported once settled, minutes after its hour, or at the ceiling.
type SettledMode string

const (
	// SettledOff exports every row but the fast kinds at the ceiling.
	SettledOff SettledMode = "off"
	// SettledShadow exports at the ceiling as SettledOff does, but stamps each
	// row when it settles and counts, at export, a row whose quantity changed
	// since, or that settled after a later row of its allowance meter.
	SettledShadow SettledMode = "shadow"
	// SettledOn exports each row once settled, every FastInterval.
	SettledOn SettledMode = "on"
)

// ParseSettledMode reads BEX_STRIPE_EXPORT_SETTLED; blank is SettledOff.
func ParseSettledMode(v string) (SettledMode, error) {
	switch mode := SettledMode(v); mode {
	case "":
		return SettledOff, nil
	case SettledOff, SettledShadow, SettledOn:
		return mode, nil
	}
	return SettledOff, fmt.Errorf("BEX_STRIPE_EXPORT_SETTLED %q must be off, shadow or on", v)
}

// EmitterStore is the slice of internal/store the emitter needs: the billing
// outbox read + stamp. *store.PGStore satisfies it.
type EmitterStore interface {
	SelectUnemittedUsage(ctx context.Context, floor time.Time, seal store.UsageSeal, limit int, requirePaymentMethod bool) ([]store.HourlyRow, error)
	MarkSettledUsage(ctx context.Context, from, before time.Time, holdKinds []string, now time.Time) ([]store.SettledStamp, error)
	MarkUsageAttempted(ctx context.Context, attempts []store.UsageExportAttempt, at time.Time) error
	RecordUsageExportResult(ctx context.Context, accepted []store.UsageExportAttempt, rejected []store.UsageExportReject, at time.Time) error
	QuarantineOldUsageAttempts(ctx context.Context, before, at time.Time) (int64, error)
	BillingExportStats(ctx context.Context, floor time.Time, seal store.UsageSeal, now time.Time, requirePaymentMethod bool) (store.BillingExportStats, error)
}

// Emitter is the seal-then-emit loop (ADR040 §3–5): it ships each sealed,
// above-floor, non-excluded usage_hourly row to Stripe with a deterministic
// meter-event identifier, then stamps emitted_at. Built only when the Stripe
// client is enabled, so with the key unset it never exists.
type Emitter struct {
	Store  EmitterStore
	Client Ingester

	// SealHours, Epoch, Interval, BatchLimit are the tunables; zero values fall
	// back to the Default… constants (Epoch zero ⇒ the BackfillHorizon floor).
	SealHours  time.Duration
	Epoch      time.Time
	Interval   time.Duration
	BatchLimit int
	Metrics    *Metrics
	// RequirePaymentMethod withholds card-less, non-comped workspaces at the
	// durable outbox read. False preserves the pre-ADR046 export path exactly.
	RequirePaymentMethod bool
	// FastKinds are meter kinds whose hourly row is final once its hour has
	// closed (written only while the hour is open, never rewritten by the
	// rollup): agent_model_cost_microusd (ADR091 D3). They seal FastSeal after
	// their window starts and are exported every FastInterval, instead of
	// waiting for SealHours. Empty ⇒ every kind waits for SealHours.
	FastKinds    []string
	FastSeal     time.Duration
	FastInterval time.Duration
	// HoldKinds are kinds kept pending in the outbox and never exported: a
	// meter whose Stripe catalog Price is not provisioned yet
	// (BEX_STRIPE_AGENT_MODEL_METER or BEX_STRIPE_CUSTOM_DOMAIN_METER unset).
	// Releasing the hold ships the backlog, so held usage is delayed, never
	// dropped.
	HoldKinds []string
	// Plans reads workspace plans for their included build minutes
	// (docs/ADR030 §13): only the part of a month's build minutes above them
	// is sent to Stripe. Nil sends build_seconds whole.
	Plans pricing.PlanReader
	// Settled is BEX_STRIPE_EXPORT_SETTLED; "" is SettledOff.
	Settled SettledMode

	now       func() time.Time
	gapOnce   sync.Once
	fastOnce  sync.Once
	fastKinds []string
}

// NewEmitter builds an Emitter with production defaults and a real clock. The
// tunable fields (SealHours/Interval/BatchLimit/Epoch) may be overridden before
// Run; main.go sets SealHours/Epoch from env.
func NewEmitter(st EmitterStore, client Ingester) *Emitter {
	return &Emitter{
		Store:        st,
		Client:       client,
		SealHours:    DefaultSealHours,
		Interval:     DefaultInterval,
		BatchLimit:   DefaultBatchLimit,
		FastSeal:     DefaultFastSeal,
		FastInterval: DefaultFastInterval,
		now:          time.Now,
	}
}

// Run drains the outbox at startup and every Interval until ctx is cancelled;
// with active fast kinds or settled export it also runs a fast pass every
// FastInterval: the fast kinds, and the settled rows (on) or their stamps
// (shadow). Both passes run on this one goroutine, so they never race each
// other.
func (e *Emitter) Run(ctx context.Context) {
	e.emitOnce(ctx, false)
	t := time.NewTicker(e.Interval)
	defer t.Stop()
	var fast <-chan time.Time
	if (len(e.activeFastKinds()) > 0 || e.settledMode() != SettledOff) && e.FastInterval > 0 {
		ft := time.NewTicker(e.FastInterval)
		defer ft.Stop()
		fast = ft.C
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			e.emitOnce(ctx, false)
		case <-fast:
			e.emitOnce(ctx, true)
		}
	}
}

// activeFastKinds is FastKinds minus HoldKinds: a held kind is never exported,
// so it gets no fast pass. Computed on first use; the fields are set before Run.
func (e *Emitter) activeFastKinds() []string {
	e.fastOnce.Do(func() {
		for _, kind := range e.FastKinds {
			if !slices.Contains(e.HoldKinds, kind) {
				e.fastKinds = append(e.fastKinds, kind)
			}
		}
	})
	return e.fastKinds
}

// settledMode is Settled, with "" read as SettledOff.
func (e *Emitter) settledMode() SettledMode {
	if e.Settled == "" {
		return SettledOff
	}
	return e.Settled
}

// fastSeal is FastSeal, or DefaultFastSeal when unset.
func (e *Emitter) fastSeal() time.Duration {
	if e.FastSeal <= 0 {
		return DefaultFastSeal
	}
	return e.FastSeal
}

func earlier(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}

func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// seal is the outbox finality horizon at now. fastOnly leaves Before at the
// zero time, so only the fast kinds and, with settled export on, the settled
// rows can qualify.
func (e *Emitter) seal(now time.Time, fastOnly bool) store.UsageSeal {
	seal := store.UsageSeal{FastKinds: e.activeFastKinds(), HoldKinds: e.HoldKinds}
	if !fastOnly {
		seal.Before = e.ceiling(now)
	}
	if len(seal.FastKinds) > 0 {
		seal.FastBefore = now.Add(-e.fastSeal())
	}
	if e.settledMode() == SettledOn {
		seal.SettledBefore = settledBefore(now)
	}
	return seal
}

// settledBefore is the window before which a settled row may ship at now.
func settledBefore(now time.Time) time.Time { return now.Add(-DefaultSettledAfter) }

// ceiling is the window before which every row is exported, settled or not.
// SealHours is a minimum: it also stays clear of every hour the catch-up can
// still write, which now - 48 h does not (the App catch-up reaches the hour
// starting at now - 48 h rounded down, the disk catch-up one more), so a row's
// export is final by construction.
func (e *Emitter) ceiling(now time.Time) time.Time {
	return earlier(now.Add(-e.SealHours), store.UsageSettledBefore(now))
}

// floor is the lowest window_start the emitter will ever export:
// max(Epoch, now−BackfillHorizon). Rows below it are permanently skipped — the
// guard that stops a first enable from shipping months of pre-billing history.
func (e *Emitter) floor(now time.Time) time.Time {
	backfill := now.Add(-BackfillHorizon)
	if e.Epoch.After(backfill) {
		return e.Epoch
	}
	return backfill
}

// emitOnce exports every currently sealed, above-floor, non-excluded un-emitted
// row (only FastKinds rows when fastOnly), draining in batches. The
// deterministic identifier deduplicates a row re-sent after a crash within
// Stripe's documented rolling uniqueness window.
//
// Quarantine and the metrics snapshot run on the full pass only; a fast pass
// just ships the fast kinds' newly sealed rows.
func (e *Emitter) emitOnce(ctx context.Context, fastOnly bool) {
	now := e.now().UTC()
	if !fastOnly {
		defer e.refreshMetrics(ctx, now)
	}
	seal := e.seal(now, fastOnly)
	floor := e.floor(now)
	ceiling := e.ceiling(now)
	e.gapOnce.Do(func() {
		log.Printf("billing: Stripe export active — floor %s (windows before it are never emitted), ceiling %s, settled export %s; fast kinds %v seal %s after their window starts",
			floor.Format(time.RFC3339), e.SealHours, e.settledMode(), e.activeFastKinds(), e.fastSeal())
	})
	if e.settledMode() == SettledShadow {
		e.markSettled(ctx, now, later(floor, ceiling))
	}
	if fastOnly {
		// The full pass ships every row the ceiling has reached, so a fast
		// pass reads only the rows above it.
		floor = later(floor, ceiling)
	}
	// With the floor at or after every seal horizon, no row is both sealed
	// and above the floor — nothing to do until more rows age past one.
	if !seal.SealsAbove(floor) {
		return
	}
	if !fastOnly {
		quarantined, err := e.Store.QuarantineOldUsageAttempts(ctx, now.Add(-ProviderDedupWindow), now)
		if err != nil {
			log.Printf("billing: quarantine expired export attempts: %v", err)
			return
		}
		if quarantined > 0 {
			log.Printf("billing: quarantined %d export attempts beyond provider deduplication window", quarantined)
		}
	}
	for {
		if ctx.Err() != nil {
			return
		}
		rows, err := e.Store.SelectUnemittedUsage(ctx, floor, seal, e.BatchLimit, e.RequirePaymentMethod)
		if err != nil {
			log.Printf("billing: select unemitted usage: %v", err)
			return
		}
		if len(rows) == 0 {
			return
		}
		emitted := e.emitRows(ctx, rows, now, map[string]bool{})
		// emitted == 0 means this pass made no progress (transient ingest failure
		// or every customer's provisioning failed) — stop rather than hot-loop;
		// the next tick retries. A short batch means the backlog is drained.
		if emitted == 0 || len(rows) < e.BatchLimit {
			return
		}
	}
}

// emitRows ensures each distinct workspace's Stripe customer exists, maps the
// rows whose customer is ready into events, ingests them, and stamps emitted_at
// only on a fully successful ingest. Returns how many rows were durably emitted.
// customerReady pre-seeds workspaces already provisioned by the caller (the
// settle export); every other workspace is provisioned once per call.
func (e *Emitter) emitRows(ctx context.Context, rows []store.HourlyRow, now time.Time, customerReady map[string]bool) int {
	attempts := make([]store.UsageExportAttempt, 0, len(rows))
	events := make([]Event, 0, len(rows))
	allowances := newAllowanceBatch()
	for _, r := range rows {
		ready, seen := customerReady[r.WorkspaceID]
		if !seen {
			err := e.ensureBillingSetup(ctx, r.WorkspaceID)
			ready = err == nil
			customerReady[r.WorkspaceID] = ready
			if !ready {
				log.Printf("billing: provision %s failed, skipping its rows this cycle: %v", r.WorkspaceID, err)
				e.Metrics.Operation("provisioning", "error")
			} else {
				e.Metrics.Operation("provisioning", "success")
			}
		}
		if !ready {
			continue
		}
		event := toEvent(r)
		attempt := store.UsageExportAttempt{Row: r, TransactionID: event.TransactionID}
		if r.AttackHour || pricing.HasAllowance(r.Kind) && e.Plans != nil {
			billed, ok := e.billedAboveAllowance(ctx, r, allowances)
			if !ok {
				continue // retried next cycle; never sent whole by mistake
			}
			// Frozen with the first attempt, so every retry sends this value
			// whatever the plan has become since.
			attempt.BilledQuantity = &billed
			event.Properties["value"] = strconv.FormatInt(billed, 10)
		}
		eventName, _, skip := stripeMeterEvent(event)
		item, isItem := invoiceItemKinds[r.Kind]
		switch {
		case isItem:
			eventName = item.eventName()
		case skip:
			eventName = "local_zero_rate"
		}
		attempt.EventName = eventName
		attempts = append(attempts, attempt)
		events = append(events, event)
	}
	if len(events) == 0 {
		return 0
	}
	if err := e.Store.MarkUsageAttempted(ctx, attempts, now); err != nil {
		log.Printf("billing: persist %d export attempts before provider call: %v", len(attempts), err)
		return 0
	}
	result := e.Client.IngestBatch(ctx, events)
	byID := make(map[string]store.UsageExportAttempt, len(attempts))
	for _, attempt := range attempts {
		byID[attempt.TransactionID] = attempt
	}
	accepted := make([]store.UsageExportAttempt, 0, len(result.Accepted))
	for _, id := range result.Accepted {
		if attempt, ok := byID[id]; ok {
			accepted = append(accepted, attempt)
		}
	}
	rejected := make([]store.UsageExportReject, 0)
	transient := 0
	for _, failure := range result.Failed {
		attempt, ok := byID[failure.TransactionID]
		if !ok {
			continue
		}
		if failure.Permanent {
			e.Metrics.Operation("meter_event", "rejected")
			rejected = append(rejected, store.UsageExportReject{Attempt: attempt, Code: failure.Code, Message: failure.Message})
		} else {
			e.Metrics.Operation("meter_event", "retryable")
			transient++
		}
	}
	if len(accepted)+len(rejected) > 0 {
		if err := e.Store.RecordUsageExportResult(ctx, accepted, rejected, now); err != nil {
			e.Metrics.Operation("local_stamp", "error")
			// Provider calls may have succeeded while the local transaction failed.
			// The immutable first-attempt timestamp bounds automatic retry; once the
			// 24h identifier window closes the rows become explicit ambiguity.
			log.Printf("billing: persist export result accepted=%d rejected=%d: %v", len(accepted), len(rejected), err)
			return 0
		}
		e.Metrics.Operation("local_stamp", "success")
	}
	for _, attempt := range accepted {
		e.Metrics.Operation("meter_event", "accepted")
		// Settled export's shadow: the row changed after it settled, so
		// exporting it then would have sent another quantity.
		if q := attempt.Row.SettledQuantity; q != nil && *q != attempt.Row.Quantity {
			e.Metrics.SettledExportMismatch(attempt.Row.Kind, mismatchQuantity)
			log.Printf("billing: settled export shadow: %s %s %s at %s settled at %d and shipped %d",
				attempt.Row.WorkspaceID, attempt.Row.ServiceID, attempt.Row.Kind, attempt.Row.WindowStart.Format(time.RFC3339), *q, attempt.Row.Quantity)
		}
	}
	if transient > 0 {
		log.Printf("billing: %d meter events remain pending after retryable provider failures", transient)
		return 0 // stop this pass so retryable rows cannot hot-loop
	}
	return len(accepted) + len(rejected)
}

// markSettled is settled export's shadow pass: it stamps every row from on
// that has settled since the last pass and counts each that settled after a
// later row of its workspace's allowance meter had, whose billed quantity
// settled export would then have frozen without it.
func (e *Emitter) markSettled(ctx context.Context, now, from time.Time) {
	stamps, err := e.Store.MarkSettledUsage(ctx, from, settledBefore(now), e.HoldKinds, now)
	if err != nil {
		log.Printf("billing: settled export shadow: %v", err)
		return
	}
	for _, st := range stamps {
		if st.LateBehind {
			e.Metrics.SettledExportMismatch(st.Kind, mismatchOrder)
			log.Printf("billing: settled export shadow: a %s row settled after a later row of its workspace's month had", st.Kind)
		}
	}
}

// usageBeforeReader is the store capability billedAboveAllowance needs;
// *store.PGStore has it.
type usageBeforeReader interface {
	UsageBefore(ctx context.Context, row store.HourlyRow) (int64, error)
}

// allowanceBatch is what one export batch learns about allowances: each
// workspace's (and whether it could be read), and for each workspace, meter
// and month the earliest hour by which the allowance was used up.
type allowanceBatch struct {
	included map[string]pricing.Included
	unread   map[string]bool
	spentBy  map[allowanceMonth]time.Time
}

type allowanceMonth struct {
	workspaceID, kind string
	month             time.Time
}

func newAllowanceBatch() *allowanceBatch {
	return &allowanceBatch{included: map[string]pricing.Included{}, unread: map[string]bool{}, spentBy: map[allowanceMonth]time.Time{}}
}

// billedAboveAllowance is the part of row r that is owed: what lies above the
// workspace plan's monthly allowance of r's meter, given the month's usage of
// that meter that sorts before r. Both inputs are fixed once r is sealed, and
// a value an earlier attempt sent is reused, so every replica and every retry
// sends the same value. ok is false when a read failed; the row then waits
// for the next cycle. An egress hour a live attack window covers owes nothing
// (w4/m709, ADR023 § Bandwidth served to a DDoS attack is not billed), and
// UsageBefore leaves such hours out of the rows after it.
func (e *Emitter) billedAboveAllowance(ctx context.Context, r store.HourlyRow, batch *allowanceBatch) (int64, bool) {
	if r.BilledQuantity != nil {
		return *r.BilledQuantity, true
	}
	if r.Quantity == 0 || r.AttackHour {
		return 0, true
	}
	reader, has := e.Store.(usageBeforeReader)
	if !has {
		return r.Quantity, true
	}
	if batch.unread[r.WorkspaceID] {
		return 0, false
	}
	included, seen := batch.included[r.WorkspaceID]
	if !seen {
		var err error
		if included, err = pricing.IncludedForWorkspace(ctx, e.Plans, r.WorkspaceID); err != nil {
			log.Printf("billing: included usage for %s: %v; its rows wait", r.WorkspaceID, err)
			batch.unread[r.WorkspaceID] = true
			return 0, false
		}
		batch.included[r.WorkspaceID] = included
	}
	allowance := included[r.Kind]
	if allowance == 0 {
		return r.Quantity, true
	}
	// A row in a later hour than one that used the allowance up sorts after
	// that row, so the allowance is spent before it and it owes its whole
	// quantity: egress has a row per resource per hour, and this spares each
	// a read. Rows in the same hour still read: the store orders resource and
	// service ids by its own collation.
	key := allowanceMonth{r.WorkspaceID, r.Kind, store.MonthStartUTC(r.WindowStart)}
	if spent, ok := batch.spentBy[key]; ok && r.WindowStart.After(spent) {
		return r.Quantity, true
	}
	before, err := reader.UsageBefore(ctx, r)
	if err != nil {
		log.Printf("billing: earlier %s for %s: %v; the row waits", r.Kind, r.WorkspaceID, err)
		return 0, false
	}
	if before+r.Quantity >= allowance {
		if spent, ok := batch.spentBy[key]; !ok || r.WindowStart.Before(spent) {
			batch.spentBy[key] = r.WindowStart
		}
	}
	return owedAbove(before, r.Quantity, allowance), true
}

// owedAbove is how much of quantity lies above allowance when before has
// already been counted against it.
func owedAbove(before, quantity, allowance int64) int64 {
	return max(before+quantity-allowance, 0) - max(before-allowance, 0)
}

func (e *Emitter) refreshMetrics(ctx context.Context, now time.Time) {
	if e.Metrics == nil {
		return
	}
	stats, err := e.Store.BillingExportStats(ctx, e.floor(now), e.seal(now, false), now, e.RequirePaymentMethod)
	if err != nil {
		e.Metrics.Operation("outbox_snapshot", "error")
		return
	}
	e.Metrics.SetExportStats(stats)
	e.Metrics.Operation("outbox_snapshot", "success")
	if stats.WithheldWorkspaces > 0 {
		log.Printf("billing: withheld sealed usage for %d workspace(s) awaiting a payment method", stats.WithheldWorkspaces)
	}
}

// ensureBillingSetup provisions a workspace's Stripe billing before its usage
// ships: the metadata-keyed Customer and the multi-item Subscription that rates
// every configured meter. Mode A exclusions are filtered by the store query
// before this point.
func (e *Emitter) ensureBillingSetup(ctx context.Context, workspaceID string) error {
	if err := e.Client.EnsureCustomer(ctx, workspaceID); err != nil {
		return err
	}
	return e.Client.EnsureContract(ctx, workspaceID)
}

// toEvent maps one sealed usage row onto a Stripe meter event. The identifier is
// a deterministic hash of the row identity so retries inside Stripe's rolling
// uniqueness window deduplicate; quantity and dimensions remain strings.
func toEvent(r store.HourlyRow) Event {
	rk := store.NormalizeResourceKind(r.ResourceKind)
	return Event{
		TransactionID: transactionID(rk, r.ServiceID, r.Kind, r.Tier, r.WindowStart),
		CustomerID:    r.WorkspaceID,
		EventType:     r.Kind,
		Timestamp:     r.WindowStart,
		Properties: map[string]string{
			"tier":          r.Tier,
			"resource_kind": rk,
			"service_id":    r.ServiceID,
			"value":         strconv.FormatInt(r.Quantity, 10),
		},
		Unbilled: r.Unbilled,
	}
}

// transactionID is sha256("<resource_kind>|<service_id>|<kind>|<tier>|<window_start RFC3339>")
// — deterministic, so the same sealed row always maps to the same idempotency
// key (ADR040 §3). Its 64 hexadecimal characters fit Stripe's 100-character
// identifier limit.
func transactionID(resourceKind, serviceID, kind, tier string, windowStart time.Time) string {
	sum := sha256.Sum256([]byte(resourceKind + "|" + serviceID + "|" + kind + "|" + tier + "|" + windowStart.UTC().Format(time.RFC3339)))
	return hex.EncodeToString(sum[:])
}
