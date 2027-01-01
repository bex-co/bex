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

package usage

import (
	"context"
	"fmt"
	"log"
	"maps"
	"slices"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/pricing"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// plan_fee.go charges a workspace plan's monthly fee, and waives it for a
// month with no services and no activity, as Render does (w4/m689, docs/ADR030
// §2, §19). Both are usage rows written once a calendar month is over, which
// the Stripe export sends as invoice items (billing/invoice_item.go).
//
// How much. The plan's listed price for the time of the month the workspace
// was on the plan, by the second, counted from its fee's start date: the
// customer's own upgrade or new workspace, or 30 days after the notice
// (internal/planfee). Two plans in one month are two lines.
//
// When. As the cron job minimum: once no meter can write the month's last hour
// any more, or earlier when the workspace's balance is settled before it is
// deleted (PlanFeeSettlement). What is written is what is owed less what is
// already written, so a second pass, a second replica or a settle whose
// deletion was refused charges nothing twice.

// PlanFeeStore keeps what the plan fees are computed from; *store.PGStore
// satisfies it.
type PlanFeeStore interface {
	PlanFeeLive(at time.Time) bool
	PlanFeePeriods(ctx context.Context, workspaceID string, from, to time.Time) ([]store.PlanFeePeriod, error)
	PlanFeesRecorded(ctx context.Context, workspaceID string, month time.Time) (map[store.PlanFeeKey]int64, error)
	RecordServiceMonths(ctx context.Context, month time.Time, datastoreWorkspaces []string) error
	WorkspaceIdleInMonth(ctx context.Context, workspaceID string, month time.Time) (bool, error)
}

// PlanFee is the monthly fee of the plan a workspace is on.
type PlanFee struct {
	Plan string `json:"plan"`
	// USDPerMonth is the plan's listed price ("17.50").
	USDPerMonth string `json:"usdPerMonth"`
	// ChargedFrom is the RFC 3339 instant the fee is charged from: in the past
	// once it is, in the future while the workspace has notice of it.
	ChargedFrom string `json:"chargedFrom"`
}

// PlanFeeWaived is the plan fee a month with no services and no activity was
// not charged.
type PlanFeeWaived struct {
	Month     string `json:"month"` // "YYYY-MM"
	Plan      string `json:"plan"`
	AmountUSD string `json:"amountUsd"`
}

// planFeesOwed is what each workspace owes for each plan in the month starting
// at month up to until, in micro-USD of whole cents.
func planFeesOwed(periods []store.PlanFeePeriod, month, until time.Time) map[store.PlanFeeKey]int64 {
	held := map[store.PlanFeeKey]time.Duration{}
	for _, p := range periods {
		from, to := p.ChargedFrom, until
		for _, t := range []time.Time{p.StartedAt, month} {
			if t.After(from) {
				from = t
			}
		}
		if !p.EndedAt.IsZero() && p.EndedAt.Before(to) {
			to = p.EndedAt
		}
		if to.After(from) {
			held[store.PlanFeeKey{WorkspaceID: p.WorkspaceID, Kind: store.UsageKindPlanFeeMicroUSD, Plan: p.Plan}] += to.Sub(from)
		}
	}
	owed := map[store.PlanFeeKey]int64{}
	whole := month.AddDate(0, 1, 0).Sub(month).Microseconds()
	for key, d := range held {
		cents := (pricing.Default.WorkspaceFeeCents(key.Plan)*d.Microseconds() + whole/2) / whole
		if cents > 0 {
			owed[key] = cents * 10_000
		}
	}
	return owed
}

// planFeesLive reports whether the plan fees are charged at now.
func (s *Service) planFeesLive(now time.Time) bool {
	return s.PlanFees != nil && s.PlanFees.PlanFeeLive(now)
}

// chargePlanFees records the workspaces that hold a service now and writes the
// fees and waivers of every month that has closed since the last one written.
func (s *Service) chargePlanFees(ctx context.Context, now time.Time) {
	now = now.UTC()
	if !s.planFeesLive(now) {
		return
	}
	if err := s.recordServiceMonth(ctx, store.MonthStartUTC(now)); err != nil {
		log.Printf("usage: plan fees: record services: %v", err)
	}
	s.chargeClosedMonths(ctx, store.UsageKindPlanFeeMicroUSD, now, func(month time.Time) error {
		return s.writePlanFees(ctx, "", month, now)
	})
}

// PlanFeeSettlement is billing's settle of a workspace's plan fee. Like
// workspaces.AccountTeardown it is not a Service verb: only billing.Settler gets
// it, from the composition root, and whoever asked for the settle was authorized
// before it.
type PlanFeeSettlement struct{ Service *Service }

// SettlePlanFee writes one workspace's plan fee not written yet, for its
// balance to be settled now: each closed month's, and the current month's so
// far. The current month's goes in its last closed hour, which the settle's
// export sends; in a month's first hour there is none, and what is owed then is
// cents. If the workspace stays, the month's close charges the rest.
func (p PlanFeeSettlement) SettlePlanFee(ctx context.Context, workspaceID string) error {
	s := p.Service
	now := s.Now().UTC()
	if !s.planFeesLive(now) {
		return nil
	}
	months, err := s.openMonths(ctx, store.UsageKindPlanFeeMicroUSD, now)
	if err != nil {
		return fmt.Errorf("plan fee: %w", err)
	}
	for _, month := range append(months, store.MonthStartUTC(now)) {
		if err := s.writePlanFees(ctx, workspaceID, month, now); err != nil {
			return fmt.Errorf("plan fee %s: %w", month.Format(periodLayout), err)
		}
	}
	return nil
}

// recordServiceMonth records which workspaces held a service in month: every
// App, Database and KeyValue there is now that was created before it ended.
func (s *Service) recordServiceMonth(ctx context.Context, month time.Time) error {
	datastores, err := s.listDatastores(ctx)
	if err != nil {
		return err
	}
	holders := map[string]bool{}
	for _, ds := range datastores {
		if ds.CreatedAt.Before(month.AddDate(0, 1, 0)) {
			holders[ds.TenantID] = true
		}
	}
	return s.PlanFees.RecordServiceMonths(ctx, month, slices.Sorted(maps.Keys(holders)))
}

// writePlanFees writes, in the last closed hour, what each workspace (or only
// workspaceID) owes for month up to until and has no row for yet, with its
// waiver where the month was idle.
func (s *Service) writePlanFees(ctx context.Context, workspaceID string, month, until time.Time) error {
	if end := month.AddDate(0, 1, 0); until.After(end) {
		until = end
	}
	window := until.Truncate(time.Hour).Add(-time.Hour)
	if window.Before(month) {
		return nil
	}
	periods, err := s.PlanFees.PlanFeePeriods(ctx, workspaceID, month, until)
	if err != nil {
		return err
	}
	owed := planFeesOwed(periods, month, until)
	if len(owed) == 0 {
		return nil
	}
	recorded, err := s.PlanFees.PlanFeesRecorded(ctx, workspaceID, month)
	if err != nil {
		return err
	}
	// A failed datastore list stops here: a workspace with only a database
	// must never look idle.
	if err := s.recordServiceMonth(ctx, month); err != nil {
		return err
	}
	byWorkspace := map[string][]store.HourlyRow{}
	add := func(key store.PlanFeeKey, amount int64) {
		if rest := amount - recorded[key]; rest > 0 {
			byWorkspace[key.WorkspaceID] = append(byWorkspace[key.WorkspaceID], store.HourlyRow{
				WorkspaceID: key.WorkspaceID, ServiceID: key.WorkspaceID, Kind: key.Kind, Tier: key.Plan,
				ResourceKind: store.ResourceKindWorkspacePlan, WindowStart: window, Quantity: rest,
			})
		}
	}
	idle := map[string]bool{}
	for key, amount := range owed {
		if _, known := idle[key.WorkspaceID]; !known {
			if idle[key.WorkspaceID], err = s.PlanFees.WorkspaceIdleInMonth(ctx, key.WorkspaceID, month); err != nil {
				return err
			}
		}
		waivedKey := store.PlanFeeKey{WorkspaceID: key.WorkspaceID, Kind: store.UsageKindPlanFeeWaivedMicroUSD, Plan: key.Plan}
		feeAmount := amount
		if !idle[key.WorkspaceID] {
			// A settle may have waived this still-open month's fee so far;
			// the month turned out not idle, so that waiver comes back in
			// the fee gross or the month nets short by what was waived.
			feeAmount += recorded[waivedKey]
		}
		add(key, feeAmount)
		if idle[key.WorkspaceID] {
			add(waivedKey, amount)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(byWorkspace)) {
		if err := s.Store.InsertFinalUsageRows(ctx, byWorkspace[id]); err != nil {
			return err
		}
	}
	return nil
}

// planFeeUsage is the plan fee's part of a usage read of until's month up to
// until: as rows, what it owes that rows charge not yet, the fee of the plan
// the workspace is on at until, and the waiver among rows where it stands.
// A past month says nothing about a fee that starts after it. All are empty
// where no fee applies. A waiver a settle wrote for a month that is not idle
// does not stand: the read adds it back to what is still owed, as the
// month's close charges it, and says no waiver.
func (s *Service) planFeeUsage(ctx context.Context, workspaceID string, rows []store.UsageSummaryRow, until time.Time) ([]store.UsageSummaryRow, *PlanFee, *PlanFeeWaived, error) {
	if !s.planFeesLive(s.Now()) {
		return nil, nil, nil, nil
	}
	month := store.MonthStartUTC(until)
	periods, err := s.PlanFees.PlanFeePeriods(ctx, workspaceID, month, until)
	if err != nil || len(periods) == 0 {
		return nil, nil, nil, err
	}
	owed := planFeesOwed(periods, month, until)
	waivedByPlan := map[string]int64{}
	for _, r := range rows {
		switch r.Kind {
		case store.UsageKindPlanFeeMicroUSD:
			owed[store.PlanFeeKey{WorkspaceID: workspaceID, Kind: r.Kind, Plan: r.Tier}] -= r.Total
		case store.UsageKindPlanFeeWaivedMicroUSD:
			waivedByPlan[r.Tier] += r.Total
		}
	}
	idle := true
	if len(waivedByPlan) > 0 {
		if idle, err = s.PlanFees.WorkspaceIdleInMonth(ctx, workspaceID, month); err != nil {
			return nil, nil, nil, err
		}
	}
	var accrued []store.UsageSummaryRow
	for _, plan := range pricing.Default.PlansWithFee() {
		rest := owed[store.PlanFeeKey{WorkspaceID: workspaceID, Kind: store.UsageKindPlanFeeMicroUSD, Plan: plan}]
		if !idle {
			rest += waivedByPlan[plan]
		}
		if rest > 0 {
			accrued = append(accrued, store.UsageSummaryRow{
				ServiceID: workspaceID, Kind: store.UsageKindPlanFeeMicroUSD, Tier: plan,
				ResourceKind: store.ResourceKindWorkspacePlan, Total: rest,
			})
		}
	}
	var waived *PlanFeeWaived
	if idle {
		waived = planFeeWaived(rows, month.Format(periodLayout))
	}
	last := periods[len(periods)-1]
	onPlan := last.EndedAt.IsZero() || !last.EndedAt.Before(until)
	cents := pricing.Default.WorkspaceFeeCents(last.Plan)
	past := month.Before(store.MonthStartUTC(s.Now()))
	if cents == 0 || !onPlan || past && !last.ChargedFrom.Before(until) {
		return accrued, nil, waived, nil
	}
	return accrued, &PlanFee{Plan: last.Plan, USDPerMonth: pricing.FormatUSD(float64(cents) / 100), ChargedFrom: last.ChargedFrom.Format(time.RFC3339)}, waived, nil
}

// planFeeWaived is the waiver among rows, the period's; nil when it has none.
func planFeeWaived(rows []store.UsageSummaryRow, period string) *PlanFeeWaived {
	var plan string
	var micro int64
	for _, r := range rows {
		if r.Kind == store.UsageKindPlanFeeWaivedMicroUSD {
			plan, micro = r.Tier, micro+r.Total
		}
	}
	if micro == 0 {
		return nil
	}
	return &PlanFeeWaived{Month: period, Plan: plan, AmountUSD: pricing.FormatUSD(float64(pricing.MicroUSDLineCents(micro)) / 100)}
}
