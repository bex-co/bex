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
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

func TestBillingMetricsAreBoundedAndSecretSafe(t *testing.T) {
	registry := prometheus.NewRegistry()
	metrics := NewMetrics(registry)
	metrics.SetEnabled(true)
	metrics.Operation("meter_event", "accepted")
	metrics.SetExportStats(store.BillingExportStats{
		PendingRows: 2, OldestPendingAge: 73 * time.Hour, RejectedRows: 1, AmbiguousRows: 1, BelowFloorRows: 3,
	})
	metrics.WebhookSucceeded(time.Unix(100, 0))

	families, err := registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{
		"bex_billing_enabled": false, "bex_billing_operations_total": false,
		"bex_billing_outbox_pending_rows": false, "bex_billing_outbox_oldest_pending_age_seconds": false,
		"bex_billing_export_rejected_rows": false, "bex_billing_export_ambiguous_rows": false,
		"bex_billing_outbox_below_floor_rows":                 false,
		"bex_billing_webhook_last_success_timestamp_seconds":  false,
		"bex_billing_outbox_oldest_early_pending_age_seconds": false,
		"bex_billing_settled_export_mismatch_total":           false,
	}
	// The settled-export shadow's counter is labelled by meter kind and
	// reason, both from fixed lists.
	bounded := map[string][]string{
		"operation": nil, "result": nil,
		"kind":   store.SettledKinds(),
		"reason": {mismatchQuantity, mismatchOrder},
	}
	for _, family := range families {
		if _, ok := want[family.GetName()]; !ok {
			t.Fatalf("unexpected billing metric %q", family.GetName())
		}
		want[family.GetName()] = true
		mismatch := family.GetName() == "bex_billing_settled_export_mismatch_total"
		for _, metric := range family.Metric {
			for _, label := range metric.Label {
				values, known := bounded[label.GetName()]
				if !known || (values == nil) == mismatch || (mismatch && !slices.Contains(values, label.GetValue())) {
					t.Fatalf("unbounded label %q=%q on %s", label.GetName(), label.GetValue(), family.GetName())
				}
			}
		}
	}
	for name, found := range want {
		if !found {
			t.Errorf("metric %s was not gathered", name)
		}
	}
}

// alertingRulesPath is the rule pack the billing alerts live in; the backend
// workflow lists it among the files its tests read.
const alertingRulesPath = "../../../../deploy/gitops/base/rules/alerting_rules.yml"

// TestAlertedBillingOperationsStartAtZero pins the two halves of one contract:
// every operation/result an alert reads is exported at 0 from the first scrape
// (so increase() counts the first failure on a new pod), and the list of those
// series is the one the rules file actually names.
func TestAlertedBillingOperationsStartAtZero(t *testing.T) {
	registry := prometheus.NewRegistry()
	NewMetrics(registry)
	families, err := registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	type series struct{ operation, result string }
	starts := map[series]float64{}
	for _, family := range families {
		if family.GetName() != "bex_billing_operations_total" {
			continue
		}
		for _, metric := range family.Metric {
			labels := map[string]string{}
			for _, label := range metric.Label {
				labels[label.GetName()] = label.GetValue()
			}
			starts[series{labels["operation"], labels["result"]}] = metric.GetCounter().GetValue()
		}
	}
	registered := map[series]bool{}
	for result, operations := range alertedOperations {
		for _, operation := range operations {
			registered[series{operation, result}] = true
			value, ok := starts[series{operation, result}]
			if !ok {
				t.Errorf("operation %q result %q is not exported before its first count", operation, result)
			} else if value != 0 {
				t.Errorf("operation %q result %q starts at %v, want 0", operation, result, value)
			}
		}
	}

	rules, err := os.ReadFile(alertingRulesPath)
	if err != nil {
		t.Fatal(err)
	}
	selector := regexp.MustCompile(`bex_billing_operations_total\{([^}]*)\}`)
	operationMatcher := regexp.MustCompile(`operation=~?"([^"]*)"`)
	resultMatcher := regexp.MustCompile(`result="([^"]*)"`)
	var seen int
	for _, match := range selector.FindAllStringSubmatch(string(rules), -1) {
		result := resultMatcher.FindStringSubmatch(match[1])
		if result == nil {
			t.Errorf("an alert reads bex_billing_operations_total{%s} without naming one result", match[1])
			continue
		}
		op := operationMatcher.FindStringSubmatch(match[1])
		if op == nil {
			t.Errorf("an alert reads bex_billing_operations_total{%s} without naming an operation", match[1])
			continue
		}
		for _, operation := range strings.Split(op[1], "|") {
			seen++
			if !registered[series{operation, result[1]}] {
				t.Errorf("alerting_rules.yml reads operation %q with result=%q but billing.NewMetrics does not register it at 0; add it to alertedOperations", operation, result[1])
			}
		}
	}
	if seen == 0 {
		t.Fatal("found no bex_billing_operations_total selector in alerting_rules.yml; the rule pack moved or its shape changed")
	}
}
