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

package sandbox

import (
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	dto "github.com/prometheus/client_model/go"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// TestCreateOutcomeSeparatesRefusalsFromSubstrateFailures is the whole point of
// the classifier: the alert built on these labels must not fire because a
// client sent bad requests, and must not be diluted by them either.
func TestCreateOutcomeSeparatesRefusalsFromSubstrateFailures(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want string
	}{
		{"success", nil, outcomeSucceeded},
		{"capacity refusal", sandboxCapacityError(), outcomeCapacity},
		{"wrapped capacity refusal", fmt.Errorf("create: %w", sandboxCapacityError()), outcomeCapacity},
		{"runtime not configured", core.ErrSandboxesUnavailable, outcomeUnavailable},
		{"unknown template", fmt.Errorf("%w: unknown template %q", core.ErrBadRequest, "nope"), outcomeRejected},
		{"denied", core.ErrForbidden, outcomeRejected},
		{"card required", core.ErrPaymentRequired, outcomeRejected},
		{"billing enforced", core.ErrBillingEnforced, outcomeRejected},
		// w22/m311: a group or workspace at its limit refuses before any runtime
		// call. Counted as a failure it would raise SandboxProvisionFailing for a
		// client that merely hit its own limit.
		{"group at its concurrency limit", (&Service{}).groupConcurrencyError(store.SandboxGroup{ID: "sbg-x", Name: "g"}, 2, 2), outcomeRejected},
		{"workspace at its cap", (&Service{}).workspaceConcurrencyError(100, 100), outcomeRejected},
		{"no group store", (&Service{}).requireGroups(), outcomeUnavailable},
		// The platform-side start failure is also a 503, and must stay a failure.
		{"sandbox did not start", sandboxStartError(StartCauseUnknown), outcomeFailed},
		{"unexplained runtime error", errors.New("connection reset by peer"), outcomeFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := createOutcome(tc.err); got != tc.want {
				t.Errorf("createOutcome(%v) = %q, want %q", tc.err, got, tc.want)
			}
		})
	}
}

func TestObserveCreateCountsEveryAttemptOnce(t *testing.T) {
	m := NewMetrics(prometheus.NewRegistry())
	m.observeCreate(nil, 2*time.Second)
	m.observeCreate(errors.New("boom"), time.Second)
	m.observeCreate(core.ErrForbidden, time.Second)

	for outcome, want := range map[string]float64{
		outcomeSucceeded: 1, outcomeFailed: 1, outcomeRejected: 1, outcomeCapacity: 0,
	} {
		if got := testutil.ToFloat64(m.creates.WithLabelValues(outcome)); got != want {
			t.Errorf("creates{outcome=%q} = %v, want %v", outcome, got, want)
		}
	}
}

// TestObserveCreateTimesOnlyRealAttempts keeps instant refusals out of the
// latency histogram: a burst of 400s would otherwise drag p95 down and mask a
// genuinely slow substrate.
func TestObserveCreateTimesOnlyRealAttempts(t *testing.T) {
	m := NewMetrics(prometheus.NewRegistry())
	m.observeCreate(core.ErrForbidden, time.Second)
	m.observeCreate(core.ErrSandboxesUnavailable, time.Second)
	if got := testutil.CollectAndCount(m.createTime); got != len(timedOutcomes) {
		t.Fatalf("a refusal made a latency series: %d series, want only the %d timed outcomes", got, len(timedOutcomes))
	}
	for _, outcome := range timedOutcomes {
		if got := createTimeSamples(t, m, outcome); got != 0 {
			t.Fatalf("timed %d refusals as %s, want none in the latency histogram", got, outcome)
		}
	}

	m.observeCreate(nil, 3*time.Second)
	m.observeCreate(sandboxCapacityError(), 300*time.Second)
	for outcome, want := range map[string]uint64{outcomeSucceeded: 1, outcomeCapacity: 1, outcomeFailed: 0} {
		if got := createTimeSamples(t, m, outcome); got != want {
			t.Fatalf("timed %d %s attempts, want %d", got, outcome, want)
		}
	}
}

// Each timed outcome's series exists at count 0 before the first create, so
// Prometheus's increase() counts a new pod's first create: a series born
// holding one sample has nothing earlier to increase from (w22/m1173).
func TestCreateTimeSeriesExistBeforeTheFirstCreate(t *testing.T) {
	m := NewMetrics(prometheus.NewRegistry())
	if got := testutil.CollectAndCount(m.createTime); got != len(timedOutcomes) {
		t.Fatalf("create-time series before any create = %d, want %d", got, len(timedOutcomes))
	}
	for _, outcome := range timedOutcomes {
		if got := createTimeSamples(t, m, outcome); got != 0 {
			t.Fatalf("%s count = %d before any create", outcome, got)
		}
	}
}

func createTimeSamples(t *testing.T, m *Metrics, outcome string) uint64 {
	t.Helper()
	var sample dto.Metric
	if err := m.createTime.WithLabelValues(outcome).(prometheus.Histogram).Write(&sample); err != nil {
		t.Fatal(err)
	}
	return sample.GetHistogram().GetSampleCount()
}

func TestNilMetricsIsANoOp(t *testing.T) {
	var m *Metrics
	m.observeCreate(errors.New("boom"), time.Second)
	m.observeTerminate(nil)
}

// TestMetricLabelsAreAClosedSet guards the ADR088 label contract: every value
// these series can carry must come from the constant set, never from anything a
// tenant chooses.
func TestMetricLabelsAreAClosedSet(t *testing.T) {
	closed := map[string]bool{
		outcomeSucceeded: true, outcomeFailed: true, outcomeCapacity: true,
		outcomeRejected: true, outcomeUnavailable: true,
	}
	for _, err := range []error{
		nil,
		errors.New("anything at all"),
		fmt.Errorf("%w: unknown template %q", core.ErrBadRequest, "tenant-chosen-name"),
		sandboxCapacityError(),
		core.ErrSandboxesUnavailable,
	} {
		if outcome := createOutcome(err); !closed[outcome] {
			t.Errorf("createOutcome(%v) = %q, which is outside the closed label set", err, outcome)
		}
	}
}

// TestAgentSessionCreatesStayOutOfTheSandboxSurfaceSignal pins the scoping
// decision. Agent sessions share this runtime but enter through their own
// dispatch, which calls createResolved directly and reports through
// bex_agent_session_provision_seconds. If they were counted here too, a single
// substrate incident would fire two alerts and neither series would answer
// "is the /v1/sandboxes API healthy" — the question ADR088 had no signal for.
func TestAgentSessionCreatesStayOutOfTheSandboxSurfaceSignal(t *testing.T) {
	svc := stubServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"os-1","status":{"state":"Creating"}}`))
	})
	svc.Metrics = NewMetrics(prometheus.NewRegistry())

	// The public verb reports.
	if _, err := svc.Create(callerCtx(), CreateRequest{Template: "node", Plan: PlanStandard}); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if got := testutil.ToFloat64(svc.Metrics.creates.WithLabelValues(outcomeSucceeded)); got != 1 {
		t.Fatalf("public create counted %v times, want 1", got)
	}

	// The shared inner path the agent-session dispatch uses does not.
	if _, err := svc.createResolved(callerCtx(), "tea-a", "node", svc.Templates["node"],
		PlanStandard, 0, &NetworkPolicy{Default: NetworkPolicyDenyAll}, nil, nil, nil); err != nil {
		t.Fatalf("createResolved: %v", err)
	}
	if got := testutil.ToFloat64(svc.Metrics.creates.WithLabelValues(outcomeSucceeded)); got != 1 {
		t.Fatalf("sandbox-surface counter = %v after an agent-path create, want it unchanged at 1", got)
	}
}

// A refused create or resume is counted by the limit that refused it and the
// verb; nothing tenant-chosen becomes a label.
func TestObserveRefusalCountsByLimitAndOp(t *testing.T) {
	m := NewMetrics(prometheus.NewRegistry())
	m.observeRefusal("group", "create")
	m.observeRefusal("group", "create")
	m.observeRefusal("workspace", "resume")
	for labels, want := range map[[2]string]float64{
		{"group", "create"}: 2, {"workspace", "resume"}: 1, {"group", "resume"}: 0, {"workspace", "create"}: 0,
	} {
		if got := testutil.ToFloat64(m.refusals.WithLabelValues(labels[0], labels[1])); got != want {
			t.Errorf("refusals%v = %v, want %v", labels, got, want)
		}
	}
	var nilMetrics *Metrics
	nilMetrics.observeRefusal("group", "create")
}
