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

// bootHistogram reads bex_agent_session_boot_seconds{phase} as count and sum.
func bootHistogram(t *testing.T, metrics *CompletionMetrics, phase string) (uint64, float64) {
	t.Helper()
	var metric dto.Metric
	if err := metrics.bootSeconds.WithLabelValues(phase).(prometheus.Histogram).Write(&metric); err != nil {
		t.Fatal(err)
	}
	return metric.GetHistogram().GetSampleCount(), metric.GetHistogram().GetSampleSum()
}

func bootStatus(t *testing.T, state, boot string) string {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"state": state, "error": "setup step failed", "boot": json.RawMessage(boot)})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// Every phase's series exists before the first boot is observed, so a new
// pod's first sample is not lost to increase() (w22/m1172).
func TestBootPhaseSeriesExistBeforeTheFirstBoot(t *testing.T) {
	metrics := NewCompletionMetrics(prometheus.NewRegistry())
	if n := testutil.CollectAndCount(metrics.bootSeconds); n != len(bootPhases) {
		t.Fatalf("boot series = %d, want %d", n, len(bootPhases))
	}
	for _, phase := range bootPhases {
		if count, _ := bootHistogram(t, metrics, phase); count != 0 {
			t.Fatalf("%s count = %d before any boot", phase, count)
		}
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
		`{"clone":21.5,"checkout":0.75,"setup":3,"first_model_request":4.25,"download":9,"tenant-chosen":1}`), nil)
	c.Metrics = metrics
	c.Reconcile(context.Background())
	if st.rows[id].Phase != PhaseCompleted {
		t.Fatalf("phase = %s", st.rows[id].Phase)
	}
	for phase, want := range map[string]float64{"clone": 21.5, "checkout": 0.75, "setup": 3, "first_model_request": 4.25} {
		if count, sum := bootHistogram(t, metrics, phase); count != 1 || sum != want {
			t.Fatalf("%s = count %d sum %v, want 1 and %v", phase, count, sum, want)
		}
	}
	if n := testutil.CollectAndCount(metrics.bootSeconds); n != len(bootPhases) {
		t.Fatalf("boot series = %d, want only the %d known phases", n, len(bootPhases))
	}
}

func TestABootValueNoBootCanTakeIsRefused(t *testing.T) {
	metrics := NewCompletionMetrics(prometheus.NewRegistry())
	metrics.observeBoot(json.RawMessage(`{"clone":-1,"checkout":"2","setup":90000,"first_model_request":null}`))
	for _, phase := range bootPhases {
		if count, _ := bootHistogram(t, metrics, phase); count != 0 {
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
		if count, _ := bootHistogram(t, metrics, phase); count != want {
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
	if count, _ := bootHistogram(t, metrics, "clone"); count != 0 {
		t.Fatalf("clone count = %d", count)
	}
}
