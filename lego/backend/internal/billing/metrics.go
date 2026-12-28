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
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// Metrics contains only account-wide gauges and counters with two bounded
// labels (operation/result, or for the settled-export shadow's counter the
// meter kind and a reason). Workspace, Stripe object, transaction, invoice,
// payment, request, and secret values never become labels.
type Metrics struct {
	enabled          prometheus.Gauge
	operations       *prometheus.CounterVec
	pendingRows      prometheus.Gauge
	oldestPendingAge prometheus.Gauge
	oldestEarlyAge   prometheus.Gauge
	rejectedRows     prometheus.Gauge
	ambiguousRows    prometheus.Gauge
	belowFloorRows   prometheus.Gauge
	lastWebhook      prometheus.Gauge
	// agentModelRevenue / agentModelWrittenOff are a calendar month's
	// agent-model revenue and write-offs (month = current | previous, UTC).
	agentModelRevenue    *prometheus.GaugeVec
	agentModelWrittenOff *prometheus.GaugeVec
	// settledMismatch counts, by kind and reason, what settled export's
	// shadow found it would have sent wrong (w2/m1204).
	settledMismatch *prometheus.CounterVec

	// finalizationMargin is the smallest margin among the cycle drafts of the
	// newest period end this process has seen, and finalizationPeriodEnd that
	// period end (ADR040 §3). Both carry the billing_reason label so that a
	// replica that has seen no draft publishes no series at all, not a zero.
	finalizationMargin    *prometheus.GaugeVec
	finalizationPeriodEnd *prometheus.GaugeVec
	marginMu              sync.Mutex
	marginPeriod          time.Time
	marginMin             time.Duration
}

// The reasons settled export's shadow counts a mismatch for: a row whose
// quantity changed after it settled, and an allowance meter's row that settled
// after a later row of its workspace's month had.
const (
	mismatchQuantity = "quantity"
	mismatchOrder    = "order"
)

// alertedOperations are, by result, the operations whose series an alert
// reads through increase() (deploy/gitops/base/rules/alerting_rules.yml), and
// the version skew that only the billing dashboard reads, the same way.
// A CounterVec child exists only once it is first used, so without this its
// first sample on a pod would already read 1, and increase() over a series that
// starts at 1 is 0: the first failure after every deploy would be a failure the
// alert never sees. Each is registered at 0 when the process starts instead,
// the way objectgw's counters are. TestAlertedBillingOperationsStartAtZero
// reads the rules file and fails when an alert names an operation missing here.
var alertedOperations = map[string][]string{
	"error": {
		"webhook_signature", "webhook_mode", "webhook_handler", "webhook_version",
		"local_stamp", "duplicate_customer", "duplicate_subscription",
		"invoice_read", "provisioning",
	},
	"skew": {"webhook_version"},
}

func NewMetrics(registerer prometheus.Registerer) *Metrics {
	m := &Metrics{
		enabled: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: "bex", Subsystem: "billing", Name: "enabled",
			Help: "Whether the external Stripe billing sink is configured (1) or estimate-only (0).",
		}),
		operations: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "bex", Subsystem: "billing", Name: "operations_total",
			Help: "Billing operations by bounded operation and result.",
		}, []string{"operation", "result"}),
		pendingRows: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: "bex", Subsystem: "billing", Name: "outbox_pending_rows",
			Help: "Usage rows awaiting a final Stripe export outcome.",
		}),
		oldestPendingAge: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: "bex", Subsystem: "billing", Name: "outbox_oldest_pending_age_seconds",
			Help: "Age of the oldest exportable pending usage row in seconds; rows withheld for want of a card are left out.",
		}),
		oldestEarlyAge: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: "bex", Subsystem: "billing", Name: "outbox_oldest_early_pending_age_seconds",
			Help: "Age, from its window start, of the oldest exportable pending row that ships before the 48h ceiling (a fast kind, or a settled row with BEX_STRIPE_EXPORT_SETTLED=on); these ship every 5 minutes, so normally under 70 minutes.",
		}),
		rejectedRows: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: "bex", Subsystem: "billing", Name: "export_rejected_rows",
			Help: "Usage rows held after a permanent provider rejection.",
		}),
		ambiguousRows: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: "bex", Subsystem: "billing", Name: "export_ambiguous_rows",
			Help: "Usage rows held after an attempted export exceeded the provider deduplication window.",
		}),
		belowFloorRows: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: "bex", Subsystem: "billing", Name: "outbox_below_floor_rows",
			Help: "Non-zero usage rows older than the export floor (BEX_STRIPE_EPOCH) that Stripe would still accept; never billed unless the floor is lowered in time.",
		}),
		lastWebhook: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: "bex", Subsystem: "billing", Name: "webhook_last_success_timestamp_seconds",
			Help: "Unix timestamp of the last signature, API-version, and mode-valid Stripe webhook.",
		}),
		agentModelRevenue: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Namespace: "bex", Subsystem: "billing", Name: "agent_model_month_revenue_microusd",
			Help: "Agent-model revenue (metered customer price) in the calendar month, micro-USD (ADR091 D10).",
		}, []string{"month"}),
		agentModelWrittenOff: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Namespace: "bex", Subsystem: "billing", Name: "agent_model_month_written_off_microusd",
			Help: "Agent-model amount on invoices marked uncollectible in the calendar month, micro-USD; above 2% of revenue is ADR091 D10's prepaid trigger.",
		}, []string{"month"}),
		settledMismatch: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "bex", Subsystem: "billing", Name: "settled_export_mismatch_total",
			Help: "Rows settled export would have sent differently, found by its shadow (BEX_STRIPE_EXPORT_SETTLED=shadow): reason quantity, the row changed after it settled; reason order, an allowance meter's row settled after a later row of its workspace's month (w2/m1204).",
		}, []string{"kind", "reason"}),
	}
	m.finalizationMargin = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Namespace: "bex", Subsystem: "billing", Name: "finalization_margin_seconds",
		Help: "Smallest margin between a cycle invoice draft's scheduled finalization and the export of its period's last usage hour, for the newest period end seen; negative means that hour misses the invoice (ADR040 §3).",
	}, []string{"billing_reason"})
	m.finalizationPeriodEnd = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Namespace: "bex", Subsystem: "billing", Name: "finalization_margin_period_end_timestamp_seconds",
		Help: "Period end (unix seconds) of the cycle drafts bex_billing_finalization_margin_seconds measures.",
	}, []string{"billing_reason"})
	registerer.MustRegister(m.finalizationMargin, m.finalizationPeriodEnd)
	registerer.MustRegister(m.enabled, m.operations, m.pendingRows, m.oldestPendingAge, m.oldestEarlyAge, m.rejectedRows, m.ambiguousRows, m.belowFloorRows, m.lastWebhook,
		m.agentModelRevenue, m.agentModelWrittenOff, m.settledMismatch)
	m.enabled.Set(0)
	// At 0 from the start, so the alert's increase() sees the first mismatch
	// after a deploy (alertedOperations).
	for _, kind := range store.SettledKinds() {
		m.settledMismatch.WithLabelValues(kind, mismatchQuantity)
	}
	for _, kind := range store.AllowanceKinds {
		m.settledMismatch.WithLabelValues(kind, mismatchOrder)
	}
	for result, operations := range alertedOperations {
		for _, operation := range operations {
			m.operations.WithLabelValues(operation, result)
		}
	}
	return m
}

func (m *Metrics) SetEnabled(enabled bool) {
	if m == nil {
		return
	}
	if enabled {
		m.enabled.Set(1)
		return
	}
	m.enabled.Set(0)
}

func (m *Metrics) Operation(operation, result string) {
	if m != nil {
		m.operations.WithLabelValues(operation, result).Inc()
	}
}

func (m *Metrics) SetExportStats(stats store.BillingExportStats) {
	if m == nil {
		return
	}
	m.pendingRows.Set(float64(stats.PendingRows))
	m.oldestPendingAge.Set(stats.OldestPendingAge.Seconds())
	m.oldestEarlyAge.Set(stats.OldestEarlyPendingAge.Seconds())
	m.rejectedRows.Set(float64(stats.RejectedRows))
	m.ambiguousRows.Set(float64(stats.AmbiguousRows))
	m.belowFloorRows.Set(float64(stats.BelowFloorRows))
}

// RecordFinalizationMargin folds one cycle draft's margin into the gauge: the
// smallest across the drafts of the newest period end, so a later boundary
// replaces an earlier one's reading.
func (m *Metrics) RecordFinalizationMargin(periodEnd time.Time, margin time.Duration) {
	if m == nil {
		return
	}
	m.marginMu.Lock()
	defer m.marginMu.Unlock()
	switch {
	case periodEnd.Before(m.marginPeriod):
		return
	case periodEnd.After(m.marginPeriod):
		m.marginPeriod, m.marginMin = periodEnd, margin
	default:
		m.marginMin = min(m.marginMin, margin)
	}
	m.finalizationMargin.WithLabelValues("subscription_cycle").Set(m.marginMin.Seconds())
	m.finalizationPeriodEnd.WithLabelValues("subscription_cycle").Set(float64(m.marginPeriod.Unix()))
}

// SettledExportMismatch counts one row settled export's shadow found it would
// have sent wrong, for reason.
func (m *Metrics) SettledExportMismatch(kind, reason string) {
	if m != nil {
		m.settledMismatch.WithLabelValues(kind, reason).Inc()
	}
}

func (m *Metrics) WebhookSucceeded(at time.Time) {
	if m != nil {
		m.lastWebhook.Set(float64(at.UTC().Unix()))
		m.Operation("webhook", "success")
	}
}

// SetAgentModelBadDebt exports one month's agent-model revenue and
// write-offs; month is "current" or "previous".
func (m *Metrics) SetAgentModelBadDebt(month string, debt store.AgentModelBadDebt) {
	if m == nil {
		return
	}
	m.agentModelRevenue.WithLabelValues(month).Set(float64(debt.RevenueMicroUSD))
	m.agentModelWrittenOff.WithLabelValues(month).Set(float64(debt.WrittenOffMicroUSD))
}
