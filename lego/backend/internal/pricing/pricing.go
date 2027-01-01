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

// Package pricing is bex's price sheet: per-unit USD rates derived from
// Render's captured public pricing (docs/render-artifacts/pricing.md) at a
// fixed discount — 30% off workspace-plan fees, compute/Postgres/KeyValue/
// build-minute/Postgres storage lines, 90% off bandwidth. It is backend-only
// (the operator never imports it) and produces the advisory estimate shown
// beside Stripe's real invoice data. The same sheet also names the Stripe
// catalog dimensions; Stripe owns authoritative rating, invoicing, and
// collection (ADR040). Workspace plan fees are monthly amounts billed as
// invoice items (w4/m689), not usage meters, and are therefore not in
// BillableMeterNames.
//
// Usage: call Default.Estimate(rows) with the UsageSummaryRows from the store
// to get an EstimatedCost. An unknown tier contributes $0 (not an error).
package pricing

import (
	"context"
	_ "embed"
	"fmt"
	"math"
	"math/big"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"k8s.io/apimachinery/pkg/util/yaml"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

//go:embed pricing.yaml
var sheetYAML []byte

// Default is the production price sheet, loaded once at package init from the
// embedded YAML. A malformed sheet panics at init — it is checked-in data
// with its own test (pricing_test.go); it must never fail silently at
// request time.
var Default = mustLoad(sheetYAML)

// Sheet maps metering dimensions to per-unit USD rates. It is immutable after
// construction.
type Sheet struct {
	publicJSON []byte             // GET /pricing's body (public.go)
	compute    map[string]float64 // tier ID → $/second for instance_seconds (service)
	postgres   map[string]float64 // tier ID → $/second for instance_seconds (postgres)
	keyvalue   map[string]float64 // tier ID → $/second for instance_seconds (key_value)
	// keyvalueMicroUSD is each paid Key Value tier's rate in micro-USD per
	// second, exact, for the KeyValueCostMeter events.
	keyvalueMicroUSD map[string]*big.Rat
	// computeMicroUSD is the same for each paid App service tier, for the
	// cron job minimum (ServiceInstanceMicroUSD).
	computeMicroUSD map[string]*big.Rat
	// postgresUSD is each paid Postgres tier's rate in USD per second,
	// exact, for pricing instance_seconds estimate lines at the basis
	// their per-tier Stripe meter charges (the q12 unit_amount_decimal),
	// as buildUSD does for build_seconds. No micro-USD consumer prices a
	// Postgres instance, so the meter price is the bill.
	postgresUSD map[string]*big.Rat
	bandwidth   float64 // $/byte for egress_bytes
	// bandwidthPerGiB is the bandwidth rate in $/GiB on its shortest decimal
	// spelling ($0.015), exact, for pricing egress estimate lines and
	// BandwidthCents. The per-byte float's shortest spelling truncates the
	// yaml literal, so pricing bytes through it — or through the float —
	// lands below the half-cent boundary at odd GiB counts (11 GiB bills
	// $0.17, not $0.16).
	bandwidthPerGiB *big.Rat
	build           float64 // $/second for build_seconds
	// buildIncluded is plan → build_seconds a month the plan includes before
	// build_seconds is charged (docs/ADR030 §13).
	buildIncluded map[string]int64
	// egressIncluded is plan → egress_bytes a month the plan includes before
	// bandwidth is charged (docs/ADR030 §14).
	egressIncluded map[string]int64
	// storage is $/GB-second of datastore storage: a Postgres's provisioned
	// capacity (storage_capacity_gb_seconds) from storageCapacityFrom, its and
	// a Key Value's used bytes (storage_gb_seconds) before it (w4/m713).
	storage float64
	// storageCapacityFrom is the UTC month start from which a Postgres bills
	// its storage capacity and a Key Value no storage; zero means never.
	storageCapacityFrom time.Time
	disk                float64 // $/GB-second of PROVISIONED capacity for disk_gb_seconds
	// sandboxSnapshot is $/GB-second of a suspended sandbox's retained image for
	// sandbox_snapshot_gb_seconds.
	sandboxSnapshot float64
	// customDomain is $/domain-second for custom_domain_seconds, the verified
	// custom domains above a plan's included count (docs/ADR030 §16).
	customDomain float64
	sandbox      float64 // $/milli-vCPU-equivalent-second for sandbox_compute_seconds
	// sandboxCPU and sandboxMemory are $/CPU-second used and $/GiB-second
	// allocated for sandbox_cpu_seconds and sandbox_memory_gb_seconds, billed
	// from sandboxUsageFrom (w22/m314), and an agent session's sandbox from
	// agentSandboxUsageFrom (w6/m566). sandboxUsageRates is each rate exact,
	// and sandboxUsageUnits, per kind, how many weighted
	// sandbox_compute_seconds units cost what one unit of it does: the Stripe
	// meter both are exported on.
	sandboxCPU            float64
	sandboxMemory         float64
	sandboxUsageFrom      time.Time
	agentSandboxUsageFrom time.Time
	sandboxUsageRates     map[string]*big.Rat
	sandboxUsageUnits     map[string]*big.Rat
	// cronMinimumMicroUSD is what a cron job active in a calendar month is
	// charged at least, in micro-USD (cronJob.minimumUsdPerMonth, w9/m448).
	cronMinimumMicroUSD int64
	// cron holds per-second cron job rates (Render's per-minute cron price ×
	// 0.70 ÷ 60, w4/m715), exact micro-USD/s for cron minimum accounting, the
	// exact cron/compute ratio for exporting onto instance_seconds.service.<tier>,
	// and the UTC hour boundary cronBilledFrom when cron_instance_seconds begins.
	cron             map[string]float64
	cronMicroUSD     map[string]*big.Rat
	cronComputeUnits map[string]*big.Rat
	cronBilledFrom   time.Time
	// sandboxUSD and sandboxSnapshotUSD are the sandbox and sandboxSnapshot
	// rates, exact, for pricing a sandbox's rows (SandboxMicroUSD).
	sandboxUSD         *big.Rat
	sandboxSnapshotUSD *big.Rat
	// storageUSD is the storage rate, exact, for pricing datastore storage
	// lines in the estimate (exactLineCents), as sandboxSnapshotUSD does for
	// a suspended sandbox's image.
	storageUSD *big.Rat
	// buildUSD, diskUSD and customDomainUSD are those rates, exact, for
	// pricing their estimate and monthly lines at the basis the bill
	// charges: the Stripe meters' q12 unit_amount_decimal (per second for
	// build, per GB-hour / domain-hour for disk and custom domains), not
	// the float64 rate products, which land on the wrong side of
	// half-cent boundaries (1800 build-seconds read 11c for a 10c bill;
	// a 231 GB disk read $40.42 against a $40.43 bill).
	buildUSD        *big.Rat
	diskUSD         *big.Rat
	customDomainUSD *big.Rat
	workspace       map[string]float64 // plan ID → $/month licensed fee (hobby/pro/scale)
	// agentModelMarkup is the platform model route's price multiplier on
	// upstream cost (ADR091 D1): every request is priced at its provider cost
	// × markup and metered as agent_model_cost_microusd. Token meters are
	// display only.
	agentModelMarkup float64
	// agentModelSpendCap is plan → default monthly agent-model spend cap in
	// micro-USD (ADR091 D5); enterprise and unknown plans take the highest one.
	agentModelSpendCap map[string]int64
	// agentModelMaxCapMultiplier bounds an admin cap override to this × the
	// plan default.
	agentModelMaxCapMultiplier float64
	// trustTiers is the D10.1 ladder, T0 first.
	trustTiers []Tier
	// agentModelUpstream is model → list price for models bex calls
	// directly, whose provider reports no cost (agentModel.upstreamPrices).
	agentModelUpstream map[string]upstreamPrice
}

// upstreamPrice is one directly called model's list price, USD per million
// tokens; cached input is the prompt-cache read rate.
type upstreamPrice struct {
	Model       string  `json:"model"`
	Input       float64 `json:"inputUsdPerMTok"`
	CachedInput float64 `json:"cachedInputUsdPerMTok"`
	Output      float64 `json:"outputUsdPerMTok"`
}

// AgentModelUpstreamCost is the upstream USD cost of one exchange with model
// from its pricing.yaml list price, and false when the sheet lists no price
// for it. cacheWrite is not billed separately by the providers listed.
func (s *Sheet) AgentModelUpstreamCost(model string, in, out, cacheRead, cacheWrite int64) (float64, bool) {
	if s == nil {
		return 0, false
	}
	p, ok := s.agentModelUpstream[model]
	if !ok {
		return 0, false
	}
	return (float64(in+cacheWrite)*p.Input + float64(cacheRead)*p.CachedInput + float64(out)*p.Output) / tokensPerMillion, true
}

// tokensPerMillion is the display basis of the platform-route token meters:
// quantities read, like OpenRouter's list prices, per 1M tokens.
const tokensPerMillion = 1_000_000

// microUSDPerUSD is agent_model_cost_microusd's unit basis: one unit is one
// micro-USD, so the meter rates at $0.000001 per unit (ADR091 D3).
const microUSDPerUSD = 1_000_000

// Agent model markup bounds checked at load: below 1 bex would sell under
// cost; above 10 is a typo, not a price.
const (
	minAgentModelMarkup = 1
	maxAgentModelMarkup = 10
)

// AgentModelMarkup is the multiplier the platform model route applies to each
// request's upstream cost to price it (ADR091 D1, pricing.yaml
// agentModel.markup).
func (s *Sheet) AgentModelMarkup() float64 {
	if s == nil {
		return 0
	}
	return s.agentModelMarkup
}

// SandboxSnapshotMeter is the Stripe dimension a suspended sandbox's retained
// image bills on: sandbox_snapshot_gb_seconds re-based to GB-hours, like
// storage_gb_hours, at the sandboxSnapshot rate (w22/m313, ADR023).
const SandboxSnapshotMeter = "sandbox_snapshot_gb_hours"

// CustomDomainMeter is the Stripe dimension the custom domains above a plan's
// included count bill on: custom_domain_seconds re-based to domain-hours, like
// disk_gb_hours, at the customDomains rate (w7/m429, docs/ADR030 §16).
const CustomDomainMeter = "custom_domain_hours"

// KeyValueCostMeter is the single Stripe dimension every paid Key Value tier
// bills on: the tier's instance seconds rated at its pricing.yaml rate, in
// micro-USD (one unit is $0.000001), like agent_model_cost_microusd (ADR091).
// One dimension instead of one per tier keeps the catalog under Stripe's 20
// items per Subscription (w5/m266 D5, ADR040).
const KeyValueCostMeter = "key_value_cost_microusd"

// KeyValueCostMicroUSD rates seconds (an integer string) of Key Value tier as
// micro-USD rounded to six decimals (and to 15 significant digits); ok is false for a free or unpriced tier.
// The arithmetic is exact rational on the rate's shortest decimal spelling (its
// pricing.yaml literal), never a float product.
func (s *Sheet) KeyValueCostMicroUSD(tier, seconds string) (string, bool) {
	if s == nil {
		return "", false
	}
	return scaleUnits(s.keyvalueMicroUSD[tier], seconds, 6)
}

// scaleUnits multiplies a decimal/integer string quantity by exact rational
// factor and renders the result as a Stripe meter value: at most places
// decimals (meterDecimal). ok is false when factor is nil or quantity is unreadable.
func scaleUnits(factor *big.Rat, quantity string, places int) (string, bool) {
	if factor == nil {
		return "", false
	}
	n, ok := new(big.Rat).SetString(quantity)
	if !ok {
		return "", false
	}
	return meterDecimal(n.Mul(n, factor), places), true
}

// SandboxMicroUSD prices what the sandbox meters billed at the rates the bill
// uses, the one sandbox pricing path (ADR094 D7): weighted milli-vCPU seconds
// at the sandbox_compute_seconds rate (w9/m178), used CPU-seconds and
// allocated GiB-seconds at the sandboxUsage rates (w6/m566), and a suspended
// sandbox's retained image at the sandboxSnapshot rate (w1/m759), each the
// rate the usage estimate rates its kind at (rateFor). It prices an agent
// session's sandboxes for its outcome.cost and one sandbox's own cost
// (store.SandboxBilledUsage). The sum is exact rational on each rate float's
// shortest decimal, rounded once to the nearest micro-USD, the unit an agent
// session's modelUSD is kept in, so it is what the rows cost to the
// micro-dollar. An unpriced part reads 0.
func (s *Sheet) SandboxMicroUSD(u store.SandboxUsage) int64 {
	if s == nil {
		return 0
	}
	usd := new(big.Rat)
	for _, part := range []struct {
		quantity int64
		rate     *big.Rat
	}{
		{u.ComputeMilliSeconds, s.sandboxUSD},
		{u.CPUSeconds, s.sandboxUsageRates[store.UsageKindSandboxCPUSeconds]},
		{u.MemoryGBSeconds, s.sandboxUsageRates[store.UsageKindSandboxMemoryGBSeconds]},
		{u.SnapshotGBSeconds, s.sandboxSnapshotUSD},
	} {
		if part.quantity > 0 && part.rate != nil {
			usd.Add(usd, new(big.Rat).Mul(big.NewRat(part.quantity, 1), part.rate))
		}
	}
	usd.Mul(usd, big.NewRat(microUSDPerUSD, 1))
	n, _ := new(big.Int).SetString(usd.FloatString(0), 10)
	return n.Int64()
}

// SandboxUsageBilledFrom is the instant sandbox billing switches to used CPU
// plus allocated memory in every workspace (sandboxUsage.billedFrom); zero
// when the sheet prices neither.
func (s *Sheet) SandboxUsageBilledFrom() time.Time {
	if s == nil {
		return time.Time{}
	}
	return s.sandboxUsageFrom
}

// AgentSandboxUsageBilledFrom is the instant an agent session's sandbox
// switches from the weighted charge to used CPU plus allocated memory, in
// every workspace (sandboxUsage.agentBilledFrom, w6/m566); zero when it never
// does. It is never before SandboxUsageBilledFrom.
func (s *Sheet) AgentSandboxUsageBilledFrom() time.Time {
	if s == nil {
		return time.Time{}
	}
	return s.agentSandboxUsageFrom
}

// StorageCapacityBilledFrom is the instant (a UTC month start) from which a
// Postgres database bills the storage capacity it has rather than the bytes it
// uses, and a Key Value's storage is not charged, in every workspace, as on
// Render (storageCapacity.billedFrom, w4/m713); zero when it never does.
func (s *Sheet) StorageCapacityBilledFrom() time.Time {
	if s == nil {
		return time.Time{}
	}
	return s.storageCapacityFrom
}

// SandboxUsageBilledAt reports whether sandbox CPU and memory metered in the
// hour starting at window are billed: the switch has happened by then.
func (s *Sheet) SandboxUsageBilledAt(window time.Time) bool {
	from := s.SandboxUsageBilledFrom()
	return !from.IsZero() && !window.Before(from)
}

// SandboxUsageWeightedUnits converts quantity (an integer string) of
// sandbox_cpu_seconds or sandbox_memory_gb_seconds into the number of weighted
// sandbox_compute_seconds units that cost the same, as a meter value of at most 15
// significant digits (StripeMeterDecimal). Both kinds are exported on that one Stripe meter
// (the catalog is at Stripe's 20 items per Subscription). The arithmetic is
// exact rational on the rates' shortest decimal spellings; ok is false for
// another kind or an unpriced sheet.
func (s *Sheet) SandboxUsageWeightedUnits(kind, quantity string) (string, bool) {
	if s == nil {
		return "", false
	}
	return scaleUnits(s.sandboxUsageUnits[kind], quantity, MaxMeterDecimals)
}

// CronMinimumMicroUSD is what a cron job active in a calendar month is charged
// at least, in micro-USD: Render's $1 minimum per cron job × 0.70 (w9/m448).
func (s *Sheet) CronMinimumMicroUSD() int64 {
	if s == nil {
		return 0
	}
	return s.cronMinimumMicroUSD
}

// CronBilledFrom is the UTC hour boundary from which cron job runs meter into
// cron_instance_seconds at Render's per-minute cron price × 0.70 (w4/m715);
// zero when the sheet defines no cron cutover.
func (s *Sheet) CronBilledFrom() time.Time {
	if s == nil {
		return time.Time{}
	}
	return s.cronBilledFrom
}

// CronBilledAt reports whether cron job runs in the hour starting at window
// meter into cron_instance_seconds at the cron per-minute rate.
func (s *Sheet) CronBilledAt(window time.Time) bool {
	from := s.CronBilledFrom()
	return !from.IsZero() && !window.Before(from)
}

// CronInstanceMicroUSD prices seconds of a cron job's tier in micro-USD, exact
// rational on the cron rate's shortest decimal spelling (its pricing.yaml
// literal); a free or unknown tier costs nothing.
func (s *Sheet) CronInstanceMicroUSD(tier string, seconds int64) *big.Rat {
	if s == nil {
		return new(big.Rat)
	}
	return instanceMicroUSD(s.cronMicroUSD[tier], seconds)
}

// CronComputeUnits converts seconds (an integer string) of a cron job's tier
// into the number of instance_seconds.service.<tier> compute units that cost
// the same, as a meter value of at most 15 significant
// digits (StripeMeterDecimal).
// Exporting onto the existing tier compute meter keeps the catalog within
// Stripe's 20 items per Subscription (w4/m715).
func (s *Sheet) CronComputeUnits(tier, seconds string) (string, bool) {
	if s == nil {
		return "", false
	}
	return scaleUnits(s.cronComputeUnits[tier], seconds, MaxMeterDecimals)
}

// ServiceInstanceMicroUSD prices seconds of an App service's instance tier in
// micro-USD, exact rational on the rate's shortest decimal spelling (its
// pricing.yaml literal); a free or unknown tier costs nothing.
func (s *Sheet) ServiceInstanceMicroUSD(tier string, seconds int64) *big.Rat {
	if s == nil {
		return new(big.Rat)
	}
	return instanceMicroUSD(s.computeMicroUSD[tier], seconds)
}

func instanceMicroUSD(rate *big.Rat, seconds int64) *big.Rat {
	if rate == nil || seconds <= 0 {
		return new(big.Rat)
	}
	return new(big.Rat).Mul(rate, big.NewRat(seconds, 1))
}

// MaxMeterDecimals and MaxMeterDigits bound a Stripe meter-event value: bex
// keeps at most 12 decimal places (its own cap), and Stripe refuses a value of
// more than 15 significant digits (meter_event_value_too_many_digits, added in
// the 2026-04-22.dahlia API version).
const (
	MaxMeterDecimals = 12
	MaxMeterDigits   = 15
	// meterScale is 10^MaxMeterDecimals, the integer a q12 price is
	// quantized to (stripeLineCents).
	meterScale = 1_000_000_000_000
)

// StripeMeterDecimal renders r as a meter-event value: rounded half-up to
// min(12, 15 - integer digits) decimal places, without the zeros the rounding
// leaves after the point. A value whose integer part alone exceeds 15 digits is
// rendered whole (no decimals); the billing export holds it as
// meter_value_too_large rather than send it (w9/m1191).
func StripeMeterDecimal(r *big.Rat) string {
	return meterDecimal(r, MaxMeterDecimals)
}

// meterDecimal is StripeMeterDecimal with a meter's own decimal cap (at most
// MaxMeterDecimals), such as Key Value's six micro-USD decimals.
func meterDecimal(r *big.Rat, maxPlaces int) string {
	places := MaxMeterDigits
	if whole := new(big.Int).Quo(new(big.Int).Abs(r.Num()), r.Denom()); whole.Sign() != 0 {
		places -= len(whole.String())
	}
	places = max(0, min(maxPlaces, places))
	// Only the zeros a rounding leaves after the point go: with no decimals
	// left, a whole number keeps its own (100000000000000 is not 1, w9/m1191).
	out := r.FloatString(places)
	if strings.Contains(out, ".") {
		out = strings.TrimRight(strings.TrimRight(out, "0"), ".")
	}
	if out == "" || out == "-0" {
		return "0"
	}
	return out
}

// BillableMeterNames returns the Stripe lookup/event names represented by this
// price sheet. Free/zero-rate instance tiers are omitted because no charge is
// due and therefore no Stripe meter or subscription item exists. The stable
// lexical order makes catalog validation and tests deterministic.
func (s *Sheet) BillableMeterNames() []string {
	names := make([]string, 0, len(s.compute)+len(s.postgres)+len(s.keyvalue)+4)
	appendTiers := func(resourceKind string, tiers map[string]float64) {
		for tier, rate := range tiers {
			if rate > 0 {
				names = append(names, "instance_seconds."+resourceKind+"."+tier)
			}
		}
	}
	appendTiers(store.ResourceKindService, s.compute)
	appendTiers(store.ResourceKindPostgres, s.postgres)
	// Key Value is one cost-denominated dimension, not one per tier: Stripe
	// caps a Subscription at 20 items (w5/m266 D5).
	for _, rate := range s.keyvalue {
		if rate > 0 {
			names = append(names, KeyValueCostMeter)
			break
		}
	}
	if s.bandwidth > 0 {
		names = append(names, "egress_gib")
	}
	if s.build > 0 {
		names = append(names, "build_seconds")
	}
	if s.storage > 0 {
		names = append(names, "storage_gb_hours")
	}
	if s.sandbox > 0 {
		names = append(names, store.UsageKindSandboxComputeSeconds)
	}
	if s.disk > 0 {
		names = append(names, "disk_gb_hours")
	}
	if s.sandboxSnapshot > 0 {
		names = append(names, SandboxSnapshotMeter)
	}
	if s.customDomain > 0 {
		names = append(names, CustomDomainMeter)
	}
	// Always billable: agentModel.markup is validated to [1, 10] at load.
	names = append(names, store.UsageKindAgentModelCostMicroUSD)
	sort.Strings(names)
	return names
}

// planFeePer is what a plan's fee covers: one fee per organization on the
// plans an org exists on (Render: "An org can contain unlimited workspaces at
// no additional cost"), else one per workspace.
func planFeePer(plan string) string {
	if core.OrganizationPlan(plan) {
		return "organization"
	}
	return "workspace"
}

// WorkspaceUSDPerMonth returns the catalog monthly fee for a workspace plan.
// listed is false for Enterprise and unknown plans (custom / no SKU). Hobby
// is listed at $0.
func (s *Sheet) WorkspaceUSDPerMonth(plan string) (usd float64, listed bool) {
	if s == nil {
		return 0, false
	}
	v, ok := s.workspace[plan]
	return v, ok
}

// WorkspaceFeeCents is a workspace plan's monthly fee in cents: 0 for a plan
// with none (Hobby, and Enterprise, whose price is not in the sheet).
func (s *Sheet) WorkspaceFeeCents(plan string) int64 {
	usd, _ := s.WorkspaceUSDPerMonth(plan)
	return USDToCents(usd)
}

// PlansWithFee are the workspace plans with a monthly fee (w4/m689).
func (s *Sheet) PlansWithFee() []string {
	var plans []string
	for _, plan := range store.WorkspacePlans {
		if s.WorkspaceFeeCents(plan) > 0 {
			plans = append(plans, plan)
		}
	}
	return plans
}

// EstimatedCost is the workspace-level cost estimate for a period.
type EstimatedCost struct {
	// TotalUSD is the sum of the per-resource figures, formatted to the
	// nearest cent (e.g. "1.23"): what a reader gets adding the Resources
	// lines. Rounding the raw float sum instead can drift a cent from what
	// those lines show, the same drift MonthlyEstimate already sums away.
	// Always present; "0.00" for empty or all-free usage.
	TotalUSD string `json:"totalUsd"`
	// Meters breaks the total down by (kind × tier × resourceKind). Each
	// entry is the sum of the displayed resource charges' rounded cents
	// for that dimension, so the meter lines add to the total exactly.
	// Dimensions whose rounded share is less than $0.01 are omitted: only
	// cents that survive per-line rounding reach the total, so accumulating
	// sub-cent dust across lines never mints a cent no line shows. Always
	// a non-nil slice (empty when there is no billable usage).
	Meters []MeterEstimate `json:"meters"`
	// Resources breaks the same total down by the resource that incurred it,
	// so a bill can answer "which service costs me money" — Meters aggregates
	// every service together and structurally cannot. Unlike Meters this keeps
	// every metered line, including free tiers and sub-cent costs, because it
	// is also the only place a reader sees *how much* was consumed. Always a
	// non-nil slice.
	Resources []ResourceEstimate `json:"resources"`
	// SandboxUsageBilledFrom is the instant (RFC 3339, UTC) from which a
	// running sandbox is billed for the CPU it uses and the memory it is
	// allocated instead of the weighted sandbox_compute_seconds charge
	// (w22/m314). Present only when the period has sandbox usage: it is what
	// explains a period that carries both, and the unbilled CPU and memory
	// lines recorded before it.
	SandboxUsageBilledFrom string `json:"sandboxUsageBilledFrom,omitempty"`
	// AgentSandboxUsageBilledFrom is the instant (RFC 3339, UTC) from which an
	// agent session's sandbox is billed the same way; until then it kept the
	// weighted charge, and its CPU and memory are unbilled lines (w6/m566).
	// Present with SandboxUsageBilledFrom when the sheet has the instant.
	AgentSandboxUsageBilledFrom string `json:"agentSandboxUsageBilledFrom,omitempty"`
	// StorageCapacityBilledFrom is the instant (RFC 3339, UTC) from which a
	// Postgres database is billed for its storage capacity and its used bytes
	// are a line shown at $0, and a Key Value's storage is not charged
	// (w4/m713). Present only when the period has datastore storage: it is
	// what explains which of the two storage lines bills.
	StorageCapacityBilledFrom string `json:"storageCapacityBilledFrom,omitempty"`
}

// ResourceEstimate is one resource's estimated cost for the period, with the
// per-meter charge lines behind it.
type ResourceEstimate struct {
	// ServiceID is the metered resource's id (App, Database, KeyValue, sandbox).
	ServiceID string `json:"serviceId"`
	// ServiceName is the user-facing display name. The price sheet cannot
	// resolve names — callers that have them (usage.Service) stamp it in;
	// otherwise it is empty and presenters fall back to ServiceID.
	ServiceName string `json:"serviceName,omitempty"`
	// ResourceKind is "service", "postgres", "key_value", or "sandbox".
	ResourceKind string `json:"resourceKind,omitempty"`
	// Deleted reports confirmed absence independently of name retention.
	// False means live or unknown; the price sheet does not resolve lifecycle.
	Deleted bool `json:"deleted,omitempty"`
	// CostUSD is this resource's estimated dollars, formatted to cents.
	CostUSD string `json:"costUsd"`
	// Charges are the meter lines behind CostUSD, in first-seen order.
	Charges []ChargeLine `json:"charges"`
}

// ChargeLine is one (kind × tier) meter's contribution to a resource's cost.
// Rate and Quantity are both expressed in Unit so that the arithmetic on the
// page is checkable by eye ("$0.0067/hr × 436.26 hr = $2.93"); the raw meter
// units (seconds, bytes, GB-seconds) are unreadable at human scale.
type ChargeLine struct {
	// Kind is the meter kind — "instance_seconds", "egress_bytes", etc.
	Kind string `json:"kind"`
	// Tier is the plan/tier id for instance_seconds meters; empty otherwise.
	Tier string `json:"tier,omitempty"`
	// Unit is the display unit both RateUSD and Quantity are quoted in —
	// "hr", "GB", "min", "GB-mo", or "vCPU-hr".
	Unit string `json:"unit"`
	// RateUSD is the per-Unit price, carrying enough decimals to be non-zero
	// for any priced meter ("0.0067"). "0" for a genuinely free tier.
	RateUSD string `json:"rateUsd"`
	// Quantity is the metered amount expressed in Unit ("436.26").
	Quantity string `json:"quantity"`
	// Included is the part of Quantity the workspace plan's included build
	// minutes covered, in Unit; empty when none did. CostUSD prices only the
	// rest.
	Included string `json:"included,omitempty"`
	// CostUSD is RateUSD × Quantity, formatted to cents. "0.00" is a real and
	// common value (free tiers, sub-cent usage) and is never omitted.
	CostUSD string `json:"costUsd"`
	// Unbilled marks sandbox CPU or memory recorded before
	// EstimatedCost.SandboxUsageBilledFrom, or for an agent session's sandbox
	// before EstimatedCost.AgentSandboxUsageBilledFrom (w6/m566): shown at a
	// rate of 0, because the sandbox compute line charged for those hours. It
	// also marks the datastore storage reading that does not bill on either
	// side of EstimatedCost.StorageCapacityBilledFrom (w4/m713).
	Unbilled bool `json:"unbilled,omitempty"`
}

// MeterEstimate is one meter dimension's contribution to the estimated total.
type MeterEstimate struct {
	// Kind is "instance_seconds", "egress_bytes", "build_seconds",
	// "storage_gb_seconds", or "sandbox_compute_seconds".
	Kind string `json:"kind"`
	// Tier is the plan/tier id for instance_seconds meters; empty for flat-rate
	// meters (egress_bytes, build_seconds, storage_gb_seconds).
	Tier string `json:"tier,omitempty"`
	// ResourceKind is "service", "postgres", "key_value", or "sandbox".
	ResourceKind string `json:"resourceKind,omitempty"`
	// CostUSD is the estimated dollar cost for this meter, formatted to cents.
	CostUSD string `json:"costUsd"`
}

// Estimate computes a dollar estimate for the given usage rows by applying the
// price sheet. Rows are aggregated by (kind × tier × resourceKind) across all
// services before pricing. An unknown tier is treated as $0 (not an error).
// Meters whose rounded cost is below $0.01 are omitted from the breakdown;
// TotalUSD is the sum of the per-resource figures, so only cents that survive
// per-line rounding appear in it. Meters is always a non-nil slice.
func (s *Sheet) Estimate(rows []store.UsageSummaryRow) EstimatedCost {
	return s.EstimateIncluding(rows, nil)
}

// Included is what a workspace plan includes a month before a meter is
// charged, by meter kind: build_seconds (Render's included pipeline minutes,
// w6/m308) and egress_bytes (its included outbound bandwidth, w6/m319).
type Included map[string]int64

// IncludedFor is what plan includes a month, keyed by every meter a plan can
// include. An unknown plan includes nothing.
func (s *Sheet) IncludedFor(plan string) Included {
	return Included{
		store.UsageKindBuildSeconds: s.buildIncluded[plan],
		store.UsageKindEgressBytes:  s.egressIncluded[plan],
	}
}

// HasAllowance reports whether a plan can include some of meter kind a month.
func HasAllowance(kind string) bool {
	_, ok := Default.IncludedFor("")[kind]
	return ok
}

// BuildCentsAbove is what seconds of build minutes above a plan's included ones
// cost, in whole cents spent: the overage a pipeline spend limit caps
// (w6/m309). A part-cent is not yet spent; the tolerance absorbs the float
// rate's representation error, so 100 minutes at $0.0035 is exactly 35.
func (s *Sheet) BuildCentsAbove(seconds, includedSeconds int64) int64 {
	if seconds <= includedSeconds {
		return 0
	}
	return int64(math.Floor(float64(seconds-includedSeconds)*s.build*100 + 1e-6))
}

// BandwidthCents is what bytes of outbound bandwidth bill at the bandwidth
// rate, to the nearest cent: the amount an attack window's credit gives back
// for hours Stripe already billed (w4/m709). Priced from the exact per-GiB
// rate when the sheet has one (half away from zero, as a debit reverses a
// credit), so it agrees with the estimate's egress line for the same bytes.
func (s *Sheet) BandwidthCents(bytes int64) int64 {
	if s != nil && s.bandwidthPerGiB != nil {
		return s.egressCents(bytes)
	}
	return int64(math.Round(float64(bytes) * s.bandwidth * 100))
}

// egressCents prices bytes at the exact per-GiB rate, in cents rounded half
// away from zero. Callers must have checked bandwidthPerGiB is set.
func (s *Sheet) egressCents(bytes int64) int64 {
	v := new(big.Rat).Mul(s.bandwidthPerGiB, big.NewRat(bytes, BytesPerGiB))
	v.Mul(v, big.NewRat(100, 1))
	neg := v.Sign() < 0
	if neg {
		v.Neg(v)
	}
	v.Add(v, big.NewRat(1, 2))
	n := new(big.Int).Quo(v.Num(), v.Denom())
	if neg {
		n.Neg(n)
	}
	return n.Int64()
}

// roundRatHalfAway rounds r to the nearest integer, half away from zero —
// the cent rounding egressCents applies inline.
func roundRatHalfAway(r *big.Rat) (int64, bool) {
	v := new(big.Rat).Set(r)
	neg := v.Sign() < 0
	if neg {
		v.Neg(v)
	}
	v.Add(v, big.NewRat(1, 2))
	n := new(big.Int).Quo(v.Num(), v.Denom())
	if !n.IsInt64() {
		return 0, false
	}
	if neg {
		n.Neg(n)
	}
	return n.Int64(), true
}

// stripeLineCents prices qty at rat the way the invoice charges it: the
// meter's unit_amount_decimal is the rate rebased to the meter's unit
// (divisor seconds per unit; 1 for per-second) and quantized to 12
// decimals (scripts/stripe-billing-setup.py's q12), and the event value
// is the quantity rebased and rendered the same way (billing's scaleDown
// is StripeMeterDecimal of qty/divisor). Cents round half away from
// zero. Neither q12 spelling — the setup script's Decimal from the yaml
// literal, this rat from the float's shortest spelling — sits on a
// 12-decimal tie at these rates, so both quantize identically. ok is
// false for an unpriced sheet.
func (s *Sheet) stripeLineCents(rat *big.Rat, qty int64, divisor int64) (int64, bool) {
	if rat == nil || qty <= 0 {
		return 0, false
	}
	priceScaled := new(big.Rat).Mul(rat, big.NewRat(divisor*100*meterScale, 1))
	scaled, ok := roundRatHalfAway(priceScaled)
	if !ok {
		return 0, false
	}
	priceCents := new(big.Rat).SetFrac(big.NewInt(scaled), big.NewInt(meterScale))
	var event *big.Rat
	if divisor == 1 {
		event = big.NewRat(qty, 1)
	} else {
		event, ok = new(big.Rat).SetString(meterDecimal(new(big.Rat).SetFrac(big.NewInt(qty), big.NewInt(divisor)), MaxMeterDecimals))
		if !ok {
			return 0, false
		}
	}
	return roundRatHalfAway(new(big.Rat).Mul(event, priceCents))
}

// BytesPerGiB is the gigabyte bandwidth is billed, shown and included in: the
// unit of the Stripe egress_gib meter and of the estimate's "GB" line. Render
// quotes its allowance in GB (render.com/docs/outbound-bandwidth); reading
// that as GiB includes a little more, never less (docs/ADR030 §14).
const BytesPerGiB = 1 << 30

// PlanReader reads a workspace's plan; *core.Base satisfies it.
type PlanReader interface {
	WorkspacePlanOf(ctx context.Context, workspaceID string) (plan string, ok bool, err error)
}

// IncludedForWorkspace is what workspaceID's plan includes a month, the one
// answer the estimate, the Stripe emitter and the allowance sweepers share.
// Where no plan applies (none wired, the default tenant) it includes nothing.
func IncludedForWorkspace(ctx context.Context, plans PlanReader, workspaceID string) (Included, error) {
	if plans == nil {
		return Included{}, nil
	}
	plan, ok, err := plans.WorkspacePlanOf(ctx, workspaceID)
	if err != nil || !ok {
		return Included{}, err
	}
	return Default.IncludedFor(plan), nil
}

// EstimateIncluding is Estimate for a workspace whose plan includes included
// a month: those are free, so only usage above them is priced. Each allowance
// is spent on its meter's rows in order, and each resource's line records how
// much of its quantity it covered.
func (s *Sheet) EstimateIncluding(rows []store.UsageSummaryRow, included Included) EstimatedCost {
	rows, covered := applyIncluded(rows, included)
	var order []meterKey
	seen := map[meterKey]bool{}
	sandboxUsage, datastoreStorage := false, false
	for _, r := range rows {
		if r.ResourceKind == store.ResourceKindSandbox && r.Total != 0 {
			switch r.Kind {
			case store.UsageKindSandboxComputeSeconds, store.UsageKindSandboxCPUSeconds, store.UsageKindSandboxMemoryGBSeconds:
				sandboxUsage = true
			}
		}
		if r.Total != 0 && (r.Kind == store.UsageKindStorageGBSeconds || r.Kind == store.UsageKindStorageCapacityGBSeconds) {
			datastoreStorage = true
		}
		if r.Unbilled {
			continue // shown on its resource's lines, never part of a total
		}
		k := meterKey{r.Kind, r.Tier, r.ResourceKind}
		if !seen[k] {
			seen[k] = true
			order = append(order, k)
		}
	}
	billedFrom, agentBilledFrom := "", ""
	if from := s.SandboxUsageBilledFrom(); sandboxUsage && !from.IsZero() {
		billedFrom = from.UTC().Format(time.RFC3339)
		if agent := s.AgentSandboxUsageBilledFrom(); !agent.IsZero() {
			agentBilledFrom = agent.UTC().Format(time.RFC3339)
		}
	}
	storageCapacityFrom := ""
	if from := s.StorageCapacityBilledFrom(); datastoreStorage && !from.IsZero() {
		storageCapacityFrom = from.UTC().Format(time.RFC3339)
	}

	resources, meterCents, totalCents := s.resourceEstimates(rows, covered)
	meters := make([]MeterEstimate, 0, len(order))
	for _, k := range order {
		// Each entry is the sum of the displayed resource charges'
		// rounded cents for that dimension, so the meter lines add to the
		// total exactly: rounding the meter's raw aggregate instead can
		// drift a cent from what the resource lines sum to.
		if meterCents[k] == 0 {
			continue // sub-cent contribution: skip meter entry
		}
		meters = append(meters, MeterEstimate{
			Kind:         k.kind,
			Tier:         k.tier,
			ResourceKind: k.resourceKind,
			CostUSD:      FormatUSD(float64(meterCents[k]) / 100),
		})
	}
	return EstimatedCost{
		// The total is the sum of the per-resource figures' rounded cents,
		// not the rounded raw float sum, so the bill always adds up.
		TotalUSD:  FormatUSD(float64(totalCents) / 100),
		Meters:    meters,
		Resources: resources,

		SandboxUsageBilledFrom:      billedFrom,
		AgentSandboxUsageBilledFrom: agentBilledFrom,
		StorageCapacityBilledFrom:   storageCapacityFrom,
	}
}

// coveredKey is one resource's line of one meter kind: the identity a
// charge line is grouped by in resourceEstimates (service, resource kind,
// meter kind, tier, unbilled), so a service that used a meter on two tiers
// (a plan change mid-month) credits each line only with what the allowance
// covered on that line, never the resource's whole covered quantity twice.
type coveredKey struct {
	serviceID, resourceKind, kind, tier string
	unbilled                            bool
}

// applyIncluded spends each allowance on its meter's rows in order. It returns
// the rows with each one's quantity cut to what is charged, and how much each
// allowance covered per resource line.
func applyIncluded(rows []store.UsageSummaryRow, included Included) ([]store.UsageSummaryRow, map[coveredKey]int64) {
	left := map[string]int64{}
	for kind, n := range included {
		if n > 0 {
			left[kind] = n
		}
	}
	if len(left) == 0 {
		return rows, nil
	}
	charged := make([]store.UsageSummaryRow, len(rows))
	covered := map[coveredKey]int64{}
	for i, r := range rows {
		charged[i] = r
		if r.Total <= 0 || left[r.Kind] <= 0 {
			continue
		}
		free := min(left[r.Kind], r.Total)
		left[r.Kind] -= free
		charged[i].Total -= free
		covered[coveredKey{r.ServiceID, r.ResourceKind, r.Kind, r.Tier, r.Unbilled}] += free
	}
	return charged, covered
}

// meterKey is one meter dimension: the Meters breakdown's grouping, a subset
// of a resource line's identity (which also carries the resource and whether
// the row is unbilled).
type meterKey struct{ kind, tier, resourceKind string }

// resourceEstimates breaks the same rows down by resource instead of by meter
// dimension. Rows are grouped by (serviceID × resourceKind) and, within a
// resource, by (kind × tier) — both in first-seen order, so the result is
// deterministic for a deterministic query. It also returns the per-meter
// dimension's share of those same rounded cents, and the sum of the
// per-resource rounded cents, which is the estimate's TotalUSD, so the total
// is exactly what a reader gets adding the resource figures — and the meter
// lines add to it exactly too.
func (s *Sheet) resourceEstimates(rows []store.UsageSummaryRow, covered map[coveredKey]int64) ([]ResourceEstimate, map[meterKey]int64, int64) {
	type resKey struct{ serviceID, resourceKind string }
	type lineKey struct {
		kind, tier string
		unbilled   bool
	}

	lines := map[resKey]map[lineKey]int64{}
	var resOrder []resKey
	lineOrder := map[resKey][]lineKey{}
	for _, r := range rows {
		if r.Total == 0 && covered[coveredKey{r.ServiceID, r.ResourceKind, r.Kind, r.Tier, r.Unbilled}] == 0 {
			continue
		}
		rk := resKey{r.ServiceID, r.ResourceKind}
		if _, seen := lines[rk]; !seen {
			lines[rk] = map[lineKey]int64{}
			resOrder = append(resOrder, rk)
		}
		lk := lineKey{r.Kind, r.Tier, r.Unbilled}
		if _, seen := lines[rk][lk]; !seen {
			lineOrder[rk] = append(lineOrder[rk], lk)
		}
		lines[rk][lk] += r.Total
	}

	out := make([]ResourceEstimate, 0, len(resOrder))
	meterCents := map[meterKey]int64{}
	var totalCents int64
	for _, rk := range resOrder {
		// The figure sums the displayed charges' rounded cents, so the
		// resource always adds up: rounding the raw float sum can drift a
		// cent from what the charges show.
		var resCents int64
		charges := make([]ChargeLine, 0, len(lineOrder[rk]))
		for _, lk := range lineOrder[rk] {
			qty := lines[rk][lk]
			rate := s.rateFor(lk.kind, lk.tier, rk.resourceKind)
			if lk.unbilled {
				rate = 0
			}
			var c int64
			var costUSD string
			if sign := MicroUSDSign(lk.kind); rate != 0 && sign != 0 {
				// Integer micro-USD meters round exact half-away-from-zero in
				// integers so float (1.0/1e6)*qty*100 cannot drift 1 ULP below
				// half-cent boundaries like $0.035.
				c = MicroUSDLineCents(sign * qty)
				costUSD = FormatUSD(float64(c) / 100)
			} else if !lk.unbilled {
				if exact, ok := s.exactLineCents(lk.kind, lk.tier, rk.resourceKind, qty); ok {
					c = exact
					costUSD = FormatUSD(float64(c) / 100)
				} else {
					cost := rate * float64(qty)
					// One rounding site feeds the resource figure, the meter
					// entry, and the total, so all three always agree.
					c = int64(math.Round(cost * 100))
					costUSD = FormatUSD(cost)
				}
			} else {
				cost := rate * float64(qty)
				// One rounding site feeds the resource figure, the meter
				// entry, and the total, so all three always agree.
				c = int64(math.Round(cost * 100))
				costUSD = FormatUSD(cost)
			}
			resCents += c
			meterCents[meterKey{lk.kind, lk.tier, rk.resourceKind}] += c
			unit := unitFor(lk.kind)
			line := ChargeLine{
				Kind:     lk.kind,
				Tier:     lk.tier,
				Unit:     unit.label,
				RateUSD:  formatRate(rate * unit.per),
				Quantity: formatQuantity(float64(qty) / unit.per),
				CostUSD:  costUSD,
				Unbilled: lk.unbilled,
			}
			if free := covered[coveredKey{rk.serviceID, rk.resourceKind, lk.kind, lk.tier, lk.unbilled}]; free > 0 {
				// Quantity stays what was used; the plan's allowance covered
				// Included of it, and Cost prices only the rest.
				line.Quantity = formatQuantity(float64(qty+free) / unit.per)
				line.Included = formatQuantity(float64(free) / unit.per)
			}
			charges = append(charges, line)
		}
		out = append(out, ResourceEstimate{
			ServiceID:    rk.serviceID,
			ResourceKind: rk.resourceKind,
			CostUSD:      FormatUSD(float64(resCents) / 100),
			Charges:      charges,
		})
		totalCents += resCents
	}
	return out, meterCents, totalCents
}

// meterUnit is the human-scale unit one meter kind is billed in, and how many
// raw meter units make one of them.
type meterUnit struct {
	label string
	per   float64
}

// unitFor maps a meter kind to its display unit. The divisors mirror the
// derivations documented in pricing.yaml: 3600 s/h, 1 GiB = 2^30 bytes, 60
// s/min, one pricing month = 730 h = 2,628,000 s, and 3,600,000
// milli-vCPU-seconds per vCPU-hour.
func unitFor(kind string) meterUnit {
	switch kind {
	case store.UsageKindInstanceSeconds:
		return meterUnit{"hr", 3600}
	case store.UsageKindCronInstanceSeconds:
		return meterUnit{"min", 60}
	case store.UsageKindEgressBytes:
		return meterUnit{"GB", BytesPerGiB}
	case store.UsageKindBuildSeconds:
		return meterUnit{"min", 60}
	case store.UsageKindStorageGBSeconds, store.UsageKindStorageCapacityGBSeconds, store.UsageKindDiskGBSeconds,
		store.UsageKindSandboxSnapshotGBSeconds, store.UsageKindObjectStorageGBSeconds:
		return meterUnit{"GB-mo", MonthSeconds}
	case store.UsageKindObjectStorageIngressBytes, store.UsageKindObjectStorageEgressBytes:
		return meterUnit{"GB", BytesPerGiB}
	case store.UsageKindSandboxMemoryGBSeconds:
		return meterUnit{"GiB-hr", 3600}
	case store.UsageKindSandboxCPUSeconds:
		return meterUnit{"CPU-hr", 3600}
	case store.UsageKindSandboxComputeSeconds:
		return meterUnit{"vCPU-hr", 3600000}
	case store.UsageKindCustomDomainSeconds:
		return meterUnit{"domain-mo", MonthSeconds}
	case store.UsageKindAgentModelInputTokens, store.UsageKindAgentModelOutputTokens,
		store.UsageKindAgentModelCacheReadTokens, store.UsageKindAgentModelCacheWriteTokens:
		return meterUnit{"1M tokens", tokensPerMillion}
	}
	if MicroUSDSign(kind) != 0 {
		return meterUnit{"USD", microUSDPerUSD}
	}
	return meterUnit{"", 1}
}

// MicroUSDSign is 1 for a kind whose quantity is already an amount charged, in
// micro-USD, -1 for one whose quantity is an amount taken off, and 0 for every
// metered kind.
func MicroUSDSign(kind string) int64 {
	switch kind {
	case store.UsageKindAgentModelCostMicroUSD, store.UsageKindCronMinimumMicroUSD, store.UsageKindPlanFeeMicroUSD:
		return 1
	case store.UsageKindPlanFeeWaivedMicroUSD:
		return -1
	}
	return 0
}

// formatRate renders a per-unit price. Rates on this sheet span four orders of
// magnitude ($0.21/GB-mo down to $0.0067/hr), so a fixed width would either
// bury the large ones in zeros or round the small ones to "0.00" — and a rate
// rounded that hard stops multiplying out to the cost beside it, which is
// exactly the arithmetic a reader checks on a bill.
func formatRate(v float64) string {
	if v == 0 {
		return "0"
	}
	return formatDecimal(v, 4, 2)
}

// formatQuantity renders a metered amount in its display unit, at two decimals
// for everyday values and widening for fractional ones (a few MB of egress is
// real usage and must not read as zero).
func formatQuantity(v float64) string {
	if v == 0 {
		return "0"
	}
	return formatDecimal(v, 3, 2)
}

// formatDecimal renders v in fixed notation with at least minDecimals places,
// widened as far as it takes to show sig significant digits, then trimmed back
// of any zeros that merely pad them.
func formatDecimal(v float64, sig, minDecimals int) string {
	decimals := minDecimals
	if exp := int(math.Floor(math.Log10(math.Abs(v)))); exp < 0 {
		if d := sig - 1 - exp; d > decimals {
			decimals = d
		}
	}
	s := strconv.FormatFloat(v, 'f', decimals, 64)
	for decimals > minDecimals && strings.HasSuffix(s, "0") {
		decimals--
		s = strconv.FormatFloat(v, 'f', decimals, 64)
	}
	return s
}

func (s *Sheet) rateFor(kind, tier, resourceKind string) float64 {
	switch kind {
	case store.UsageKindInstanceSeconds:
		rate, _ := s.instanceRate(tier, resourceKind)
		return rate
	case store.UsageKindCronInstanceSeconds:
		if resourceKind == store.ResourceKindService {
			return s.cron[tier]
		}
	case store.UsageKindEgressBytes:
		return s.bandwidth
	case store.UsageKindBuildSeconds:
		return s.build
	case store.UsageKindStorageGBSeconds:
		// Used bytes, the basis a Postgres and a Key Value were billed on before
		// storageCapacity.billedFrom; the reads mark the rows from it Unbilled,
		// which rates them 0 whatever this returns (w4/m713). A Free Postgres
		// or Key Value includes its fixed storage at $0, as Render's Free
		// Postgres does (w4/427, ADR030).
		if tier == "free" {
			return 0
		}
		if resourceKind == store.ResourceKindPostgres || resourceKind == store.ResourceKindKeyValue {
			return s.storage
		}
	case store.UsageKindStorageCapacityGBSeconds:
		// A Postgres's provisioned capacity, every instance's, as Render bills
		// it from storageCapacity.billedFrom (w4/m713); the reads mark the rows
		// before it Unbilled. Free stays included at $0 (w4/427), and a Key
		// Value has no storage rate on Render.
		if tier == "free" {
			return 0
		}
		if resourceKind == store.ResourceKindPostgres {
			return s.storage
		}
	case store.UsageKindSandboxComputeSeconds:
		if resourceKind == store.ResourceKindSandbox {
			return s.sandbox
		}
	case store.UsageKindSandboxCPUSeconds:
		// Used CPU and allocated memory, as Render bills a sandbox (w22/m314).
		// What was recorded before the switch reaches the estimate as an
		// Unbilled row, which is rated 0 whatever this returns.
		if resourceKind == store.ResourceKindSandbox {
			return s.sandboxCPU
		}
	case store.UsageKindSandboxMemoryGBSeconds:
		if resourceKind == store.ResourceKindSandbox {
			return s.sandboxMemory
		}
	case store.UsageKindSandboxSnapshotGBSeconds:
		// The three object storage kinds have no case: Render has published no
		// price, so they are shadow meters shown at $0 (ADR112 D8) until the
		// user sets one.
		if resourceKind == store.ResourceKindSandbox {
			return s.sandboxSnapshot
		}
	case store.UsageKindDiskGBSeconds:
		// A service disk's flat per-GB rate: no tier dimension, because Render
		// prices a disk by size alone regardless of the plan it hangs off.
		if resourceKind == store.ResourceKindService {
			return s.disk
		}
	case store.UsageKindCustomDomainSeconds:
		// The meter writes only the domains above the plan's included count,
		// so every domain-second is charged (docs/ADR030 §16).
		if resourceKind == store.ResourceKindCustomDomains {
			return s.customDomain
		}
	case store.UsageKindCronMinimumMicroUSD:
		// The row already carries the top-up to the cron job minimum
		// (w9/m448), in micro-USD.
		if resourceKind == store.ResourceKindService {
			return 1.0 / microUSDPerUSD
		}
	case store.UsageKindPlanFeeMicroUSD, store.UsageKindPlanFeeWaivedMicroUSD:
		// A plan's fee, and what an idle month takes off it (w4/m689).
		if resourceKind == store.ResourceKindWorkspacePlan {
			return float64(MicroUSDSign(kind)) / microUSDPerUSD
		}
	case store.UsageKindAgentModelCostMicroUSD:
		// The row already carries the marked-up customer price (ADR091 D1);
		// the token rows beside it are display only and rate $0.
		if resourceKind == store.ResourceKindAgentSession {
			return 1.0 / microUSDPerUSD
		}
	}
	return 0
}

// MicroUSDLineCents rounds integer micro-USD to whole cents half away from
// zero in exact integer arithmetic (1 cent = 10,000 micro-USD). Using float
// (1.0/microUSDPerUSD)*float64(micro)*100 drifts 1 ULP below half-cent
// boundaries like $0.035 (35,000 micro-USD → 3.4999999999999996 → $0.03).
// Estimate's *_microusd lines and agent session ModelCost share this one
// rounding site so exact half-cent totals round half-up and print identical
// cents on every surface.
func MicroUSDLineCents(micro int64) int64 {
	if micro < 0 {
		return -((-micro + 5_000) / 10_000)
	}
	return (micro + 5_000) / 10_000
}

// exactLineCents prices one estimate line from the sheet's exact rational
// rate for its kind, rounded to integer micro-USD and then to cents
// (MicroUSDLineCents) — the same two-stage rounding the cron minimum's
// top-up credits and the sandbox cost sum use. It covers the kinds the
// bill computes from an exact rate (service and Key Value instances, cron
// instances, the sandbox kinds, datastore storage, and egress, which
// rounds direct instead: a byte is finer than the micro-USD window, so
// snapping would round up quantities a byte under a half-cent boundary
// that the bill rounds down; build, disk and custom-domain seconds and
// a Postgres's instance seconds round direct at their Stripe meters' q12
// basis instead (stripeLineCents), the two-stage snap reading a cent over
// the bill they charge); ok is
// false for a
// kind with no exact
// rate, a non-positive quantity, or a sheet that prices none, and the
// caller falls back to the float rate. Pricing these through the float64
// rate reads a cent under the billed amount at every exact half-cent
// quantity (35,000 micro-USD of run time rounds half up exact, 1 ULP below
// the boundary in float), so the estimate would under-read its own bill.
func (s *Sheet) exactLineCents(kind, tier, resourceKind string, qty int64) (int64, bool) {
	if s == nil || qty <= 0 {
		return 0, false
	}
	// rateMicro is the exact rate in micro-USD per raw meter unit. The
	// compute, Key Value and cron rats are already micro-USD; the sandbox
	// rats are USD, scaled here.
	var rateMicro *big.Rat
	scale := func(usd *big.Rat) *big.Rat {
		if usd == nil {
			return nil
		}
		return new(big.Rat).Mul(usd, big.NewRat(microUSDPerUSD, 1))
	}
	switch kind {
	case store.UsageKindEgressBytes:
		if s.bandwidthPerGiB != nil {
			return s.egressCents(qty), true
		}
	case store.UsageKindInstanceSeconds:
		switch resourceKind {
		case store.ResourceKindService:
			rateMicro = s.computeMicroUSD[tier]
		case store.ResourceKindKeyValue:
			rateMicro = s.keyvalueMicroUSD[tier]
		case store.ResourceKindPostgres:
			// Mirrors the meter: a Postgres instance bills its per-tier
			// Stripe meter (seconds at the q12 price), as build_seconds
			// does; the float product lands on the wrong side of
			// half-cent boundaries (131400 basic-1gb seconds read 67c
			// for a 66c bill, 26280 pro-4gb seconds 38c for 39c).
			return s.stripeLineCents(s.postgresUSD[tier], qty, 1)
		}
	case store.UsageKindCronInstanceSeconds:
		if resourceKind == store.ResourceKindService {
			rateMicro = s.cronMicroUSD[tier]
		}
	case store.UsageKindSandboxComputeSeconds:
		if resourceKind == store.ResourceKindSandbox {
			rateMicro = scale(s.sandboxUSD)
		}
	case store.UsageKindSandboxCPUSeconds, store.UsageKindSandboxMemoryGBSeconds:
		if resourceKind == store.ResourceKindSandbox {
			rateMicro = scale(s.sandboxUsageRates[kind])
		}
	case store.UsageKindSandboxSnapshotGBSeconds:
		if resourceKind == store.ResourceKindSandbox {
			rateMicro = scale(s.sandboxSnapshotUSD)
		}
	case store.UsageKindStorageGBSeconds:
		// Mirrors rateFor: a Free datastore's storage is included at $0, and
		// only a Postgres or a Key Value bills used storage.
		if tier != "free" && (resourceKind == store.ResourceKindPostgres || resourceKind == store.ResourceKindKeyValue) {
			rateMicro = scale(s.storageUSD)
		}
	case store.UsageKindStorageCapacityGBSeconds:
		// Mirrors rateFor: Free is included at $0, and a Key Value has no
		// storage-capacity rate.
		if tier != "free" && resourceKind == store.ResourceKindPostgres {
			rateMicro = scale(s.storageUSD)
		}
	case store.UsageKindBuildSeconds:
		// Mirrors rateFor: build seconds price on every resource kind.
		return s.stripeLineCents(s.buildUSD, qty, 1)
	case store.UsageKindDiskGBSeconds:
		if resourceKind == store.ResourceKindService {
			return s.stripeLineCents(s.diskUSD, qty, 3600)
		}
	case store.UsageKindCustomDomainSeconds:
		if resourceKind == store.ResourceKindCustomDomains {
			return s.stripeLineCents(s.customDomainUSD, qty, 3600)
		}
	}
	if rateMicro == nil {
		return 0, false
	}
	micro := new(big.Rat).Mul(rateMicro, big.NewRat(qty, 1))
	rounded, ok := new(big.Int).SetString(micro.FloatString(0), 10)
	if !ok || !rounded.IsInt64() {
		return 0, false
	}
	return MicroUSDLineCents(rounded.Int64()), true
}

// FormatUSD renders a USD amount rounded half away from zero to the cent
// ("1.23", "-0.42"). It is the one USD formatter every agent-model and usage
// read uses, so the same spend prints the same string on every surface. An
// amount that rounds to zero prints "0.00", never "-0.00".
func FormatUSD(v float64) string {
	cents := math.Round(v * 100)
	if cents == 0 {
		return "0.00"
	}
	return fmt.Sprintf("%.2f", cents/100)
}

// --- YAML loading ---

type tierRate struct {
	Tier         string  `json:"tier"`
	USDPerSecond float64 `json:"usdPerSecond"`
}

type planPrice struct {
	Plan        string  `json:"plan"`
	USDPerMonth float64 `json:"usdPerMonth"`
	// Per is what the fee covers: "workspace", or "organization" for Scale
	// and Enterprise, whose one fee covers all of an org's workspaces and is
	// charged on its primary (w7/m464, ADR115 D2, ADR030 §2).
	Per string `json:"per"`
}

type bandwidthFile struct {
	USDPerByte float64 `json:"usdPerByte"`
	IncludedGB []struct {
		Plan string `json:"plan"`
		GB   int64  `json:"gb"`
	} `json:"includedGB"`
}

type buildFile struct {
	USDPerSecond    float64 `json:"usdPerSecond"`
	IncludedMinutes []struct {
		Plan    string `json:"plan"`
		Minutes int64  `json:"minutes"`
	} `json:"includedMinutes"`
}

type gbSecondRate struct {
	USDPerGBSecond float64 `json:"usdPerGBSecond"`
}

// sandboxRate is the weighted rate that sandboxUsage replaces from its
// billedFrom (agentBilledFrom for agent sessions). Its Stripe meter carries
// the used CPU and memory too.
type sandboxRate struct {
	USDPerWeightedSecond float64 `json:"usdPerWeightedSecond"`
}

// sandboxUsage is pricing.yaml's sandboxUsage section: the used-CPU and
// allocated-memory rates and the instant they replace the weighted charge.
type sandboxUsage struct {
	BilledFrom           string  `json:"billedFrom"`
	AgentBilledFrom      string  `json:"agentBilledFrom"`
	USDPerCPUSecond      float64 `json:"usdPerCPUSecond"`
	USDPerMemoryGBSecond float64 `json:"usdPerMemoryGBSecond"`
}

// cronJobFile is pricing.yaml's cronJob section: the monthly minimum plus the
// per-tier per-second cron rates and the UTC hour cutover they begin at.
type cronJobFile struct {
	MinimumUSDPerMonth float64    `json:"minimumUsdPerMonth"`
	BilledFrom         string     `json:"billedFrom"`
	Tiers              []tierRate `json:"tiers"`
}

// sheetFile is pricing.yaml. Its customer-facing sections are publicSheet
// (public.go), which GET /pricing serves as they are; the rest stays private.
type sheetFile struct {
	publicSheet
	// StorageCapacity is the instant datastore storage switches to Render's
	// basis (w4/m713); the rate stays the public storage section's.
	StorageCapacity struct {
		BilledFrom string `json:"billedFrom"`
	} `json:"storageCapacity"`
	// CustomDomains stays private until bex.co quotes it (public.go).
	CustomDomains struct {
		USDPerDomainSecond float64 `json:"usdPerDomainSecond"`
	} `json:"customDomains"`
	CronJob    cronJobFile `json:"cronJob"`
	AgentModel struct {
		Markup             float64 `json:"markup"`
		MaxCapMultiplier   float64 `json:"maxCapMultiplier"`
		MonthlySpendCapUSD []struct {
			Plan string  `json:"plan"`
			USD  float64 `json:"usd"`
		} `json:"monthlySpendCapUsd"`
		TrustTiers     []tierFile      `json:"trustTiers"`
		UpstreamPrices []upstreamPrice `json:"upstreamPrices"`
	} `json:"agentModel"`
}

// parseSandboxUsage loads the sandboxUsage section. An absent section prices
// neither kind and never switches. A priced one needs billedFrom on a UTC hour
// boundary (usage is kept by the hour, so no hour is billed on two models) and
// the weighted rate, whose Stripe meter both kinds are exported on.
// agentBilledFrom, when set, is an hour boundary too and not before
// billedFrom: an agent session's rows from it are billed, and the reads leave
// every row before billedFrom out of the bill.
func (s *Sheet) parseSandboxUsage(f sandboxUsage) error {
	if f == (sandboxUsage{}) {
		return nil
	}
	from, err := time.Parse(time.RFC3339, f.BilledFrom)
	if err != nil || !from.Equal(from.Truncate(time.Hour)) {
		return fmt.Errorf("sandboxUsage.billedFrom %q must be an RFC 3339 instant on an hour boundary", f.BilledFrom)
	}
	if f.AgentBilledFrom != "" {
		agent, err := time.Parse(time.RFC3339, f.AgentBilledFrom)
		if err != nil || !agent.Equal(agent.Truncate(time.Hour)) || agent.Before(from) {
			return fmt.Errorf("sandboxUsage.agentBilledFrom %q must be an RFC 3339 instant on an hour boundary, not before billedFrom", f.AgentBilledFrom)
		}
		s.agentSandboxUsageFrom = agent.UTC()
	}
	if s.sandboxUSD == nil {
		return fmt.Errorf("sandboxUsage needs sandbox.usdPerWeightedSecond: its Stripe meter carries both kinds")
	}
	s.sandboxUsageFrom = from.UTC()
	s.sandboxCPU, s.sandboxMemory = f.USDPerCPUSecond, f.USDPerMemoryGBSecond
	s.sandboxUsageRates = map[string]*big.Rat{}
	s.sandboxUsageUnits = map[string]*big.Rat{}
	for kind, rate := range map[string]float64{
		store.UsageKindSandboxCPUSeconds:      f.USDPerCPUSecond,
		store.UsageKindSandboxMemoryGBSeconds: f.USDPerMemoryGBSecond,
	} {
		if math.IsNaN(rate) || math.IsInf(rate, 0) || rate <= 0 {
			return fmt.Errorf("sandboxUsage rate for %s must be positive, got %v", kind, rate)
		}
		r, _ := new(big.Rat).SetString(strconv.FormatFloat(rate, 'f', -1, 64))
		s.sandboxUsageRates[kind] = r
		s.sandboxUsageUnits[kind] = new(big.Rat).Quo(r, s.sandboxUSD)
	}
	return nil
}

// parseCronJob loads pricing.yaml's cronJob.billedFrom and cronJob.tiers after
// compute has been loaded (each cron tier exports onto its compute tier's
// Stripe meter by exact rational ratio cronRate / computeRate). Both fields may
// be omitted together on minimal test sheets; setting either requires a UTC
// hour-boundary billedFrom and a positive rate for every paid compute tier.
func (s *Sheet) parseCronJob(f cronJobFile) error {
	if f.BilledFrom == "" && len(f.Tiers) == 0 {
		return nil
	}
	from, err := time.Parse(time.RFC3339, f.BilledFrom)
	if err != nil || !from.Equal(from.Truncate(time.Hour)) {
		return fmt.Errorf("cronJob.billedFrom %q must be an RFC 3339 instant on an hour boundary", f.BilledFrom)
	}
	s.cronBilledFrom = from.UTC()
	s.cron = make(map[string]float64, len(f.Tiers))
	s.cronMicroUSD = make(map[string]*big.Rat, len(f.Tiers))
	s.cronComputeUnits = make(map[string]*big.Rat, len(f.Tiers))
	for _, e := range f.Tiers {
		if e.Tier == "" {
			return fmt.Errorf("cronJob.tiers entry has empty tier")
		}
		if _, dup := s.cron[e.Tier]; dup {
			return fmt.Errorf("cronJob.tiers lists tier %s twice", e.Tier)
		}
		if math.IsNaN(e.USDPerSecond) || math.IsInf(e.USDPerSecond, 0) || e.USDPerSecond <= 0 {
			return fmt.Errorf("cronJob.tiers %s must have a positive rate, got %v", e.Tier, e.USDPerSecond)
		}
		computeMicro := s.computeMicroUSD[e.Tier]
		if computeMicro == nil {
			return fmt.Errorf("cronJob.tiers %s has no paid compute tier to export on", e.Tier)
		}
		r, ok := new(big.Rat).SetString(strconv.FormatFloat(e.USDPerSecond, 'f', -1, 64))
		if !ok {
			return fmt.Errorf("cronJob.tiers %s has a non-finite rate", e.Tier)
		}
		s.cron[e.Tier] = e.USDPerSecond
		cronMicro := new(big.Rat).Mul(r, big.NewRat(microUSDPerUSD, 1))
		s.cronMicroUSD[e.Tier] = cronMicro
		s.cronComputeUnits[e.Tier] = new(big.Rat).Quo(cronMicro, computeMicro)
	}
	for tier, rate := range s.compute {
		if rate > 0 {
			if _, ok := s.cron[tier]; !ok {
				return fmt.Errorf("cronJob.tiers is missing paid compute tier %s", tier)
			}
		}
	}
	return nil
}

func mustLoad(raw []byte) *Sheet {
	s, err := parseSheet(raw)
	if err != nil {
		panic(fmt.Sprintf("pricing: %v", err))
	}
	return s
}

// parseExactRates loads the exact (rat) forms of the sandbox, sandbox
// snapshot and storage rates, split out of parseSheet to keep it under the
// lint complexity ceiling.
func (s *Sheet) parseExactRates(f sheetFile) error {
	if rate := f.Sandbox.USDPerWeightedSecond; rate > 0 {
		r, ok := new(big.Rat).SetString(strconv.FormatFloat(rate, 'f', -1, 64))
		if !ok {
			return fmt.Errorf("sandbox has a non-finite rate")
		}
		s.sandboxUSD = r
	}
	if rate := f.SandboxSnapshot.USDPerGBSecond; rate > 0 {
		r, ok := new(big.Rat).SetString(strconv.FormatFloat(rate, 'f', -1, 64))
		if !ok {
			return fmt.Errorf("sandboxSnapshot has a non-finite rate")
		}
		s.sandboxSnapshotUSD = r
	}
	if rate := f.Storage.USDPerGBSecond; rate > 0 {
		r, ok := new(big.Rat).SetString(strconv.FormatFloat(rate, 'f', -1, 64))
		if !ok {
			return fmt.Errorf("storage has a non-finite rate")
		}
		s.storageUSD = r
	}
	if rate := f.Build.USDPerSecond; rate > 0 {
		r, ok := new(big.Rat).SetString(strconv.FormatFloat(rate, 'f', -1, 64))
		if !ok {
			return fmt.Errorf("build has a non-finite rate")
		}
		s.buildUSD = r
	}
	if rate := f.Disk.USDPerGBSecond; rate > 0 {
		r, ok := new(big.Rat).SetString(strconv.FormatFloat(rate, 'f', -1, 64))
		if !ok {
			return fmt.Errorf("disk has a non-finite rate")
		}
		s.diskUSD = r
	}
	if rate := f.CustomDomains.USDPerDomainSecond; rate > 0 {
		r, ok := new(big.Rat).SetString(strconv.FormatFloat(rate, 'f', -1, 64))
		if !ok {
			return fmt.Errorf("customDomains has a non-finite rate")
		}
		s.customDomainUSD = r
	}
	if rate := f.Bandwidth.USDPerByte; rate > 0 {
		// Per GiB, not per byte: the per-byte float's shortest spelling
		// truncates the last digits the yaml literal carries, while the
		// per-GiB product spells exactly ($0.015).
		r, ok := new(big.Rat).SetString(strconv.FormatFloat(rate*BytesPerGiB, 'f', -1, 64))
		if !ok {
			return fmt.Errorf("bandwidth has a non-finite rate")
		}
		s.bandwidthPerGiB = r
	}
	return nil
}

func parseSheet(raw []byte) (*Sheet, error) {
	var f sheetFile
	if err := yaml.UnmarshalStrict(raw, &f); err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}
	if f.Version == "" {
		return nil, fmt.Errorf("version field is required")
	}
	s := &Sheet{
		compute:         make(map[string]float64, len(f.Compute)),
		postgres:        make(map[string]float64, len(f.Postgres)),
		keyvalue:        make(map[string]float64, len(f.KeyValue)),
		bandwidth:       f.Bandwidth.USDPerByte,
		build:           f.Build.USDPerSecond,
		storage:         f.Storage.USDPerGBSecond,
		sandbox:         f.Sandbox.USDPerWeightedSecond,
		disk:            f.Disk.USDPerGBSecond,
		sandboxSnapshot: f.SandboxSnapshot.USDPerGBSecond,
		customDomain:    f.CustomDomains.USDPerDomainSecond,
		workspace:       make(map[string]float64, len(f.Workspace)),

		agentModelMarkup: f.AgentModel.Markup,
	}
	if err := s.parseExactRates(f); err != nil {
		return nil, err
	}
	if err := s.parseSandboxUsage(f.SandboxUsage); err != nil {
		return nil, err
	}
	if from := f.StorageCapacity.BilledFrom; from != "" {
		// A UTC month start keeps every month on one storage basis, which
		// is what lets a compacted month be classified by its month alone
		// (store.storageShown).
		at, err := time.Parse(time.RFC3339, from)
		if err != nil || !at.Equal(time.Date(at.UTC().Year(), at.UTC().Month(), 1, 0, 0, 0, 0, time.UTC)) {
			return nil, fmt.Errorf("storageCapacity.billedFrom %q must be an RFC 3339 instant on a UTC month start", from)
		}
		s.storageCapacityFrom = at.UTC()
	}
	if rate := f.CustomDomains.USDPerDomainSecond; math.IsNaN(rate) || math.IsInf(rate, 0) || rate < 0 {
		return nil, fmt.Errorf("customDomains.usdPerDomainSecond %v must be a non-negative rate", rate)
	}
	if usd := f.CronJob.MinimumUSDPerMonth; math.IsNaN(usd) || math.IsInf(usd, 0) || usd < 0 {
		return nil, fmt.Errorf("cronJob.minimumUsdPerMonth %v must be a non-negative amount", usd)
	} else {
		s.cronMinimumMicroUSD = int64(math.Round(usd * microUSDPerUSD))
	}
	if m := f.AgentModel.Markup; math.IsNaN(m) || m < minAgentModelMarkup || m > maxAgentModelMarkup {
		return nil, fmt.Errorf("agentModel.markup %v must be between %d and %d", m, minAgentModelMarkup, maxAgentModelMarkup)
	}
	if err := s.parseSpendControls(f); err != nil {
		return nil, err
	}
	if err := s.parseAgentModelUpstream(f); err != nil {
		return nil, err
	}
	if err := s.parseCompute(f); err != nil {
		return nil, err
	}
	if err := s.parseCronJob(f.CronJob); err != nil {
		return nil, err
	}
	if err := s.parsePostgres(f); err != nil {
		return nil, err
	}
	if err := s.parseKeyValue(f); err != nil {
		return nil, err
	}
	if err := s.parseIncluded(f); err != nil {
		return nil, err
	}
	if err := s.parseWorkspace(f); err != nil {
		return nil, err
	}
	public, err := publicSheetJSON(f)
	if err != nil {
		return nil, fmt.Errorf("public sheet: %w", err)
	}
	s.publicJSON = public
	return s, nil
}

// parseAgentModelUpstream reads agentModel.upstreamPrices, one model at a
// time.
func (s *Sheet) parseAgentModelUpstream(f sheetFile) error {
	s.agentModelUpstream = make(map[string]upstreamPrice, len(f.AgentModel.UpstreamPrices))
	for _, p := range f.AgentModel.UpstreamPrices {
		if _, dup := s.agentModelUpstream[p.Model]; p.Model == "" || dup {
			return fmt.Errorf("agentModel.upstreamPrices: empty or duplicate model %q", p.Model)
		}
		for _, rate := range []float64{p.Input, p.CachedInput, p.Output} {
			if math.IsNaN(rate) || math.IsInf(rate, 0) || rate < 0 {
				return fmt.Errorf("agentModel.upstreamPrices: %q has an invalid rate", p.Model)
			}
		}
		s.agentModelUpstream[p.Model] = p
	}
	return nil
}

// parseCompute reads the compute tiers' per-second rates.
func (s *Sheet) parseCompute(f sheetFile) error {
	for _, e := range f.Compute {
		if e.Tier == "" {
			return fmt.Errorf("compute entry has empty tier")
		}
		s.compute[e.Tier] = e.USDPerSecond
		if e.USDPerSecond > 0 {
			r, ok := new(big.Rat).SetString(strconv.FormatFloat(e.USDPerSecond, 'f', -1, 64))
			if !ok {
				return fmt.Errorf("compute tier %s has a non-finite rate", e.Tier)
			}
			if s.computeMicroUSD == nil {
				s.computeMicroUSD = map[string]*big.Rat{}
			}
			s.computeMicroUSD[e.Tier] = r.Mul(r, big.NewRat(1_000_000, 1))
		}
	}
	return nil
}

// parsePostgres reads the Postgres tiers' per-second rates.
func (s *Sheet) parsePostgres(f sheetFile) error {
	for _, e := range f.Postgres {
		if e.Tier == "" {
			return fmt.Errorf("postgres entry has empty tier")
		}
		s.postgres[e.Tier] = e.USDPerSecond
		if e.USDPerSecond > 0 {
			r, ok := new(big.Rat).SetString(strconv.FormatFloat(e.USDPerSecond, 'f', -1, 64))
			if !ok {
				return fmt.Errorf("postgres tier %s has a non-finite rate", e.Tier)
			}
			if s.postgresUSD == nil {
				s.postgresUSD = map[string]*big.Rat{}
			}
			s.postgresUSD[e.Tier] = r
		}
	}
	return nil
}

// parseKeyValue reads the Key Value tiers' per-second rates.
func (s *Sheet) parseKeyValue(f sheetFile) error {
	for _, e := range f.KeyValue {
		if e.Tier == "" {
			return fmt.Errorf("keyvalue entry has empty tier")
		}
		s.keyvalue[e.Tier] = e.USDPerSecond
		if e.USDPerSecond > 0 {
			r, ok := new(big.Rat).SetString(strconv.FormatFloat(e.USDPerSecond, 'f', -1, 64))
			if !ok {
				return fmt.Errorf("keyvalue tier %s has a non-finite rate", e.Tier)
			}
			if s.keyvalueMicroUSD == nil {
				s.keyvalueMicroUSD = map[string]*big.Rat{}
			}
			s.keyvalueMicroUSD[e.Tier] = r.Mul(r, big.NewRat(1_000_000, 1))
		}
	}
	return nil
}

// parseIncluded reads each plan's included build minutes and bandwidth.
func (s *Sheet) parseIncluded(f sheetFile) error {
	s.buildIncluded = make(map[string]int64, len(f.Build.IncludedMinutes))
	for _, e := range f.Build.IncludedMinutes {
		if !slices.Contains(store.WorkspacePlans, e.Plan) {
			return fmt.Errorf("build includedMinutes plan %q is not a workspace plan", e.Plan)
		}
		if _, dup := s.buildIncluded[e.Plan]; dup {
			return fmt.Errorf("build includedMinutes lists plan %s twice", e.Plan)
		}
		if e.Minutes < 0 {
			return fmt.Errorf("build includedMinutes for %s is negative", e.Plan)
		}
		s.buildIncluded[e.Plan] = e.Minutes * 60
	}
	s.egressIncluded = make(map[string]int64, len(f.Bandwidth.IncludedGB))
	for _, e := range f.Bandwidth.IncludedGB {
		if !slices.Contains(store.WorkspacePlans, e.Plan) {
			return fmt.Errorf("bandwidth includedGB plan %q is not a workspace plan", e.Plan)
		}
		if _, dup := s.egressIncluded[e.Plan]; dup {
			return fmt.Errorf("bandwidth includedGB lists plan %s twice", e.Plan)
		}
		if e.GB < 0 {
			return fmt.Errorf("bandwidth includedGB for %s is negative", e.Plan)
		}
		s.egressIncluded[e.Plan] = e.GB * BytesPerGiB
	}
	return nil
}

// parseWorkspace reads the workspace plans' monthly fees and checks every
// plan is priced.
func (s *Sheet) parseWorkspace(f sheetFile) error {
	for _, e := range f.Workspace {
		if e.Plan == "" {
			return fmt.Errorf("workspace entry has empty plan")
		}
		switch e.Plan {
		case store.PlanHobby, store.PlanPro, store.PlanScale:
		default:
			return fmt.Errorf("workspace plan %q is not a cataloged monthly SKU", e.Plan)
		}
		if e.USDPerMonth < 0 {
			return fmt.Errorf("workspace plan %s has negative usdPerMonth", e.Plan)
		}
		if want := planFeePer(e.Plan); e.Per != want {
			return fmt.Errorf("workspace plan %s is charged per %q, not %q (ADR115 D2)", e.Plan, want, e.Per)
		}
		s.workspace[e.Plan] = e.USDPerMonth
	}
	for _, plan := range []string{store.PlanHobby, store.PlanPro, store.PlanScale} {
		if _, ok := s.workspace[plan]; !ok {
			return fmt.Errorf("workspace is missing plan %s", plan)
		}
	}
	if s.workspace[store.PlanHobby] != 0 {
		return fmt.Errorf("workspace hobby usdPerMonth must be 0")
	}
	if s.workspace[store.PlanPro] <= 0 || s.workspace[store.PlanScale] <= 0 {
		return fmt.Errorf("workspace pro and scale usdPerMonth must be positive")
	}
	return nil
}
