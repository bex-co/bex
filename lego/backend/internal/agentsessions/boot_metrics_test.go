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

package agentsessions

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	dto "github.com/prometheus/client_model/go"
)

// bootHistogram reads bex_agent_session_boot_seconds{phase,source} as count
// and sum.
func bootHistogram(t *testing.T, metrics *CompletionMetrics, phase, source string) (uint64, float64) {
	t.Helper()
	var metric dto.Metric
	if err := metrics.bootSeconds.WithLabelValues(phase, source).(prometheus.Histogram).Write(&metric); err != nil {
		t.Fatal(err)
	}
	return metric.GetHistogram().GetSampleCount(), metric.GetHistogram().GetSampleSum()
}

// bootSamples counts a phase's samples under every source.
func bootSamples(t *testing.T, metrics *CompletionMetrics, phase string) uint64 {
	t.Helper()
	var n uint64
	for _, source := range bootSources {
		count, _ := bootHistogram(t, metrics, phase, source)
		n += count
	}
	return n
}

func bootStatus(t *testing.T, state, boot string) string {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"state": state, "error": "setup step failed", "boot": json.RawMessage(boot)})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// Every phase's series exists under every source before the first boot is
// observed, so a new pod's first sample is not lost to increase()
// (w22/m1172, ADR111 D12).
func TestBootPhaseSeriesExistBeforeTheFirstBoot(t *testing.T) {
	metrics := NewCompletionMetrics(prometheus.NewRegistry())
	if n := testutil.CollectAndCount(metrics.bootSeconds); n != len(bootPhases)*len(bootSources) {
		t.Fatalf("boot series = %d, want %d", n, len(bootPhases)*len(bootSources))
	}
	for _, phase := range bootPhases {
		if count := bootSamples(t, metrics, phase); count != 0 {
			t.Fatalf("%s count = %d before any boot", phase, count)
		}
	}
}

// ADR111 D12: a boot from a snapshot and a boot that cloned land in series of
// their own, and a report with no source, or one the platform does not know,
// counts as unknown.
func TestABootIsCountedUnderItsCheckoutsSource(t *testing.T) {
	metrics := NewCompletionMetrics(prometheus.NewRegistry())
	metrics.observeBoot(json.RawMessage(`{"clone":30,"checkout":1,"first_model_request":1,"source":"clone"}`))
	metrics.observeBoot(json.RawMessage(`{"checkout":2.5,"first_model_request":1,"source":"snapshot"}`))
	metrics.observeBoot(json.RawMessage(`{"checkout":3,"source":"tenant-chosen"}`))
	metrics.observeBoot(json.RawMessage(`{"checkout":4}`))
	for _, want := range []struct {
		phase, source string
		count         uint64
		sum           float64
	}{
		{"clone", "clone", 1, 30}, {"checkout", "clone", 1, 1}, {"clone", "snapshot", 0, 0},
		{"checkout", "snapshot", 1, 2.5}, {"first_model_request", "snapshot", 1, 1}, {"checkout", bootSourceUnknown, 2, 7},
	} {
		if count, sum := bootHistogram(t, metrics, want.phase, want.source); count != want.count || sum != want.sum {
			t.Fatalf("%s{source=%s} = count %d sum %v, want %d and %v", want.phase, want.source, count, sum, want.count, want.sum)
		}
	}
	if n := testutil.CollectAndCount(metrics.bootSeconds); n != len(bootPhases)*len(bootSources) {
		t.Fatalf("boot series = %d, want only the known sources'", n)
	}
}

// Every provision outcome's series exists at count 0 before the first
// dispatch, so the first provision a new pod makes, the cold one after a
// deploy, is not lost to increase() (w22/m1173).
func TestProvisionSeriesExistBeforeTheFirstDispatch(t *testing.T) {
	metrics := NewCompletionMetrics(prometheus.NewRegistry())
	if n := testutil.CollectAndCount(metrics.provisionLatency); n != len(provisionOutcomes) {
		t.Fatalf("provision series = %d, want %d", n, len(provisionOutcomes))
	}
	for _, outcome := range provisionOutcomes {
		if count := provisionSamples(t, metrics, outcome); count != 0 {
			t.Fatalf("%s count = %d before any dispatch", outcome, count)
		}
	}
}

// A settled turn's boot phases appear with the values its driver reported;
// a phase the platform does not know, and a value no boot can take, are
// refused.
func TestASettledTurnRecordsItsBootPhases(t *testing.T) {
	reg := prometheus.NewRegistry()
	metrics := NewCompletionMetrics(reg)
	c, st, _, id := completerFixture(bootStatus(t, "succeeded",
		`{"clone":21.5,"checkout":0.75,"setup":3,"first_model_request":4.25,"download":9,"tenant-chosen":1,"source":"clone"}`), nil)
	c.Metrics = metrics
	c.Reconcile(context.Background())
	if st.rows[id].Phase != PhaseCompleted {
		t.Fatalf("phase = %s", st.rows[id].Phase)
	}
	for phase, want := range map[string]float64{"clone": 21.5, "checkout": 0.75, "setup": 3, "first_model_request": 4.25} {
		if count, sum := bootHistogram(t, metrics, phase, "clone"); count != 1 || sum != want {
			t.Fatalf("%s = count %d sum %v, want 1 and %v", phase, count, sum, want)
		}
	}
	if n := testutil.CollectAndCount(metrics.bootSeconds); n != len(bootPhases)*len(bootSources) {
		t.Fatalf("boot series = %d, want only the known phases'", n)
	}
}

func TestABootValueNoBootCanTakeIsRefused(t *testing.T) {
	metrics := NewCompletionMetrics(prometheus.NewRegistry())
	metrics.observeBoot(json.RawMessage(`{"clone":-1,"checkout":"2","setup":90000,"first_model_request":null,"source":"clone"}`))
	for _, phase := range bootPhases {
		if count := bootSamples(t, metrics, phase); count != 0 {
			t.Fatalf("%s observed %d times from an unbelievable value", phase, count)
		}
	}
}

// A turn whose agent never got its prompt (a setup step failed) records the
// phases that ended and none for the first model request, once however often
// it is finalized.
func TestAFailedTurnRecordsTheBootPhasesThatEnded(t *testing.T) {
	metrics := NewCompletionMetrics(prometheus.NewRegistry())
	c, st, _, id := completerFixture(bootStatus(t, "failed", `{"clone":30,"checkout":1}`), nil)
	c.Metrics = metrics
	listed := st.rows[id]
	c.finalize(context.Background(), listed)
	c.finalize(context.Background(), listed)
	if st.rows[id].Phase != PhaseFailed {
		t.Fatalf("phase = %s", st.rows[id].Phase)
	}
	for phase, want := range map[string]uint64{"clone": 1, "checkout": 1, "setup": 0, "first_model_request": 0} {
		if count := bootSamples(t, metrics, phase); count != want {
			t.Fatalf("%s count = %d, want %d", phase, count, want)
		}
	}
}

// The status file is the sandbox's own: a boot report bex-api cannot read
// must never keep the turn from settling.
func TestAMalformedBootReportStillSettlesTheTurn(t *testing.T) {
	metrics := NewCompletionMetrics(prometheus.NewRegistry())
	c, st, _, id := completerFixture(bootStatus(t, "succeeded", `"clone took 20 s"`), nil)
	c.Metrics = metrics
	c.Reconcile(context.Background())
	if st.rows[id].Phase != PhaseCompleted {
		t.Fatalf("phase = %s", st.rows[id].Phase)
	}
	if count := bootSamples(t, metrics, "clone"); count != 0 {
		t.Fatalf("clone count = %d", count)
	}
}
