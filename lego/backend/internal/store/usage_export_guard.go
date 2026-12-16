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
	"log"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/prometheus/client_golang/prometheus"
)

// A usage_hourly row Stripe has seen (an export attempt stamped, or a state
// other than pending) is final: ADR040 §3 bills the invoice from it and the
// usage page shows it (w2/m1203). Every writer of the table leaves such a row
// alone: an overwrite refuses it, and an addition lands in the open hour
// instead. The usage_hourly_keep_exported trigger backs both up.

// usageRowOpenSQL is the ON CONFLICT … DO UPDATE guard of a writer that
// changes usage_hourly.quantity: the row has not been attempted or emitted.
const usageRowOpenSQL = `usage_hourly.billing_export_state = 'pending'
		  AND usage_hourly.billing_export_attempted_at IS NULL`

// Outcomes of bex_usage_write_after_export_total.
const (
	// usageWriteRefused: an overwrite that would have changed an exported row
	// was dropped.
	usageWriteRefused = "refused"
	// usageWriteRedirected: an addition for an exported hour was added to the
	// open hour instead.
	usageWriteRedirected = "redirected"
)

var usageWritesAfterExport = prometheus.NewCounterVec(prometheus.CounterOpts{
	Namespace: "bex", Name: "usage_write_after_export_total",
	Help: "Writes that reached a usage_hourly row already exported to Stripe, by usage kind and outcome (refused: an overwrite that would have changed it; redirected: an addition moved to the open hour). Zero in steady state.",
}, []string{"kind", "outcome"})

// RegisterUsageWriteMetrics registers bex_usage_write_after_export_total.
func RegisterUsageWriteMetrics(registerer prometheus.Registerer) {
	registerer.MustRegister(usageWritesAfterExport)
}

func countUsageWriteAfterExport(kind, outcome string, resourceKind string, window time.Time) {
	usageWritesAfterExport.WithLabelValues(kind, outcome).Inc()
	log.Printf("usage: write to exported %s %s row of %s %s", resourceKind, kind, window.UTC().Format(time.RFC3339), outcome)
}

// addToOpenUsageHour runs add for window and, when add reports the row exported
// (applied false), for the open hour instead, so the amount is billed once and
// the exported row stays as Stripe saw it. It fails when the open hour's row is
// exported too.
func addToOpenUsageHour(kind, resourceKind string, window time.Time, add func(window time.Time) (applied bool, err error)) error {
	applied, err := add(window)
	if applied || err != nil {
		return err
	}
	late := time.Now().UTC().Truncate(time.Hour)
	if !late.After(window) {
		late = window.Add(time.Hour)
	}
	countUsageWriteAfterExport(kind, usageWriteRedirected, resourceKind, window)
	if applied, err = add(late); err != nil {
		return err
	}
	if !applied {
		return errUsageHoursExported{kind: kind, window: window, late: late}
	}
	return nil
}

type errUsageHoursExported struct {
	kind         string
	window, late time.Time
}

func (e errUsageHoursExported) Error() string {
	return "usage " + e.kind + ": rows for " + e.window.Format(time.RFC3339) + " and " + e.late.Format(time.RFC3339) + " are both past export"
}

// rowMissing reports whether err is the empty RETURNING of a guarded upsert.
func rowMissing(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

// ignoreRowMissing drops the empty RETURNING of a refused guarded upsert.
func ignoreRowMissing(err error) error {
	if rowMissing(err) {
		return nil
	}
	return err
}

// UsageLateWriteRecords is how many writes the usage_hourly_keep_exported
// trigger has kept off an exported row: writes that bypassed the Go guards.
func (s *PGStore) UsageLateWriteRecords(ctx context.Context) (int64, error) {
	var n int64
	err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM usage_late_writes`).Scan(&n)
	return n, err
}
